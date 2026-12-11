// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package atomicfile replaces a file whole or not at all. What is written goes to
// a new file beside the file, which is synced to the disk and renamed over the
// file once it holds everything: a reader sees the old content or the new one,
// and so does the file after a crash, never a part of the new one.
//
// The file that a path names is the one that is replaced: where the path is a
// link, such as one to a file that a dotfile manager keeps, the link stays and
// the file that it leads to changes (Options.ReplaceLink replaces the link
// instead). The new file is made in the folder of that file, as a rename does not
// cross file systems, and never in the temporary directory, which the phone app
// cannot write to.
//
// Windows does not replace a file that another program holds open, as a scanner
// of viruses, the indexer of the search or a reader of the same file does for a
// moment: there the rename is tried again for a while (see rename_windows.go).
package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Options say how a file is written. The zero value writes a file for its owner
// only, through the link that its path may be, into a folder that is there.
type Options struct {
	// Perm is the mode of the file, 0o600 where it is zero. The file must have
	// it: one that cannot have it is not written.
	Perm fs.FileMode
	// KeepPerm keeps the mode of the file that is replaced, which its owner may
	// have chosen, and gives Perm to a new file only. A file system that does not
	// take the mode that is kept, as one that has no modes, keeps the one that it
	// gives: that is no reason to lose what is written.
	KeepPerm bool
	// DirPerm, where it is not zero, is the mode of the folders that are made
	// where the folder of the file is missing. Where it is zero, none is made.
	DirPerm fs.FileMode
	// ReplaceLink replaces the link that the path may be with the new file, and
	// leaves the file that the link leads to as it is: a program that is installed
	// into a folder of programs, where a link may lead to the copy of a package
	// manager, becomes a file of that folder.
	ReplaceLink bool
	// Pattern is the name of the new file, as os.CreateTemp takes it: a * in it
	// is replaced with a random string. Where it is empty, the name is a dot, the
	// name of the file, a random string and .tmp, so that a new file that a crash
	// leaves behind is no file of the kind of the file. A program that is run
	// before it replaces the old one keeps the extension of the file, which
	// Windows runs a program by.
	Pattern string
}

// renameWait is how long a rename that another program holds back is tried
// again, as cmd/go does for its own files on Windows.
const renameWait = 2 * time.Second

// File is the new content of a file, which replaces the file when it is
// committed. Its methods are not safe for concurrent use.
type File struct {
	file *os.File
	// target is the file that the new one replaces.
	target string
	// perm is the mode of the new file, and kept whether it is the one of the
	// file that is replaced, which the file system may refuse.
	perm fs.FileMode
	kept bool
	// closed is set once the new file is closed, with what closing it said, and
	// done once it is renamed or removed.
	closed bool
	err    error
	done   bool
}

// errDone refuses to commit a file twice, or one that was discarded.
var errDone = errors.New("atomicfile: the file was committed or discarded")

// Create starts the new content of the file at path: a new, empty file in the
// folder of the file, which Write fills and Commit renames over the file.
// Discard removes it unless Commit renamed it: defer it.
func Create(path string, options Options) (*File, error) {
	target := path
	if !options.ReplaceLink {
		var err error
		if target, err = Target(path); err != nil {
			return nil, err
		}
	}
	perm, kept := options.Perm, false
	if perm == 0 {
		perm = 0o600
	}
	if options.KeepPerm {
		if info, err := os.Stat(target); err == nil {
			perm, kept = info.Mode().Perm(), true
		}
	}
	directory := filepath.Dir(target)
	if options.DirPerm != 0 {
		if err := os.MkdirAll(directory, options.DirPerm); err != nil {
			return nil, err
		}
	}
	pattern := options.Pattern
	if pattern == "" {
		pattern = "." + filepath.Base(target) + "-*.tmp"
	}
	file, err := os.CreateTemp(directory, pattern)
	if err != nil {
		return nil, err
	}
	return &File{file: file, target: target, perm: perm, kept: kept}, nil
}

// WriteFile replaces the file at path with content, whole or not at all.
func WriteFile(path string, content []byte, options Options) error {
	file, err := Create(path, options)
	if err != nil {
		return err
	}
	defer file.Discard()
	if _, err := file.Write(content); err != nil {
		return err
	}
	return file.Commit()
}

// Write adds p to the new content.
func (f *File) Write(p []byte) (int, error) { return f.file.Write(p) }

// Name is the path of the new file. Once it is closed it holds the new content
// with its mode, and a program can be run from it before it replaces the old one.
func (f *File) Name() string { return f.file.Name() }

// Close ends the new content: it is synced to the disk, so that the rename
// cannot reach the disk before it does, it is closed, and it gets its mode. It
// does not replace the file; Commit closes it as well.
func (f *File) Close() error {
	if !f.closed {
		f.closed = true
		f.err = f.finish()
	}
	return f.err
}

// finish syncs and closes the new file, and gives it its mode.
func (f *File) finish() error {
	err := f.file.Sync()
	if closeErr := f.file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// os.CreateTemp makes the file for its owner only.
	if f.perm != 0o600 {
		if err := os.Chmod(f.file.Name(), f.perm); err != nil && !f.kept {
			return err
		}
	}
	return nil
}

// Commit replaces the file with the new content, which it closes first. The new
// file is gone after it: renamed, or removed when Commit fails.
func (f *File) Commit() error {
	if f.done {
		return errDone
	}
	err := f.Close()
	if err == nil {
		err = rename(f.file.Name(), f.target)
	}
	if err != nil {
		f.Discard()
		return err
	}
	f.done = true
	return nil
}

// Discard removes the new file, unless Commit has renamed it over the file. It
// can be called more than once.
func (f *File) Discard() {
	if f.done {
		return
	}
	f.done = true
	if !f.closed {
		f.closed, f.err = true, errDone
		_ = f.file.Close()
	}
	_ = os.Remove(f.file.Name())
}

// rename renames the file at name over target, and tries again for a while where
// another program holds one of them (held), with longer pauses each time.
func rename(name, target string) error {
	return retry(func() error { return replace(name, target) }, held, renameWait, time.Sleep)
}

// retry calls attempt until it succeeds, fails with an error that transient does
// not take for one that passes, or the pauses between the attempts add up to
// wait. It returns what the last attempt said.
func retry(attempt func() error, transient func(error) bool, wait time.Duration, sleep func(time.Duration)) error {
	pause := 5 * time.Millisecond
	var waited time.Duration
	for {
		err := attempt()
		if err == nil || !transient(err) || waited >= wait {
			return err
		}
		sleep(pause)
		waited += pause
		pause = min(2*pause, 200*time.Millisecond)
	}
}

// maxLinks is how many links are followed to the file that a path stands for. The
// kernels of Unix give up after 40.
const maxLinks = 40

// Target is the file that a write to path replaces: path itself, or, where path is
// a link, the file that the links lead to, which may not exist. A link that leads
// through a folder that does not exist and back out of it, by "..", leads to no
// file, and Target fails.
func Target(path string) (string, error) {
	original := path
	for range maxLinks {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&fs.ModeSymlink == 0 {
			// A file that is missing or is no link is the one to write; what else may be
			// wrong with it shows when it is.
			return path, nil
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			// A relative link leads from the folder that holds it as the system walks it:
			// that folder may be a link, too.
			directory, err := filepath.EvalSymlinks(filepath.Dir(path))
			if err != nil {
				return "", err
			}
			target = within(directory, target)
		}
		if path, err = walked(target); err != nil {
			return "", err
		}
	}
	return "", &fs.PathError{Op: "write", Path: original, Err: errors.New("too many levels of links")}
}

// within is the path that the relative target of a link names from directory,
// where links are: as it is written, but on Windows, which takes a ".." as it is
// written, joined.
func within(directory, target string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(directory, target)
	}
	return strings.TrimSuffix(directory, "/") + "/" + target
}

// walked is path with the folders of it as the system walks them to its file: a
// ".." leaves the folder that a link before it leads to, and not the one that
// holds the link, which filepath.Clean and filepath.Join take it for. What does
// not exist is kept as it is written; a ".." out of such a folder leads to no
// file, as the system says it. Windows takes a ".." as it is written, so that
// there path is left as it is.
func walked(path string) (string, error) {
	if runtime.GOOS == "windows" {
		return path, nil
	}
	folder, file := filepath.Split(path)
	// missing are the folders of path that are not there, below folder.
	var missing []string
	for {
		real, err := filepath.EvalSymlinks(folder)
		if err == nil {
			folder = real
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		// The folder is not there: it is looked for above, as it is written.
		parent, name := filepath.Split(strings.TrimRight(folder, "/"))
		folder, missing = parent, append([]string{name}, missing...)
		if folder == "" {
			break
		}
	}
	// filepath.Join would take a folder that is not there away with the ".." after
	// it, and name a file beside it that path does not lead to.
	if len(missing) > 0 && (file == ".." || slices.Contains(missing, "..")) {
		return "", &fs.PathError{Op: "write", Path: path, Err: fs.ErrNotExist}
	}
	return filepath.Join(append(append([]string{folder}, missing...), file)...), nil
}
