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

package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// read is the content of the file at path, or why it has none, as a test says it.
func read(path string) string {
	content, err := os.ReadFile(path) //nolint:gosec // A file of the test.
	if err != nil {
		return err.Error()
	}
	return string(content)
}

// names are the names of the entries of directory.
func names(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	return found
}

// isLink reports whether path is a link.
func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

// modeOf is the mode of path, or why it has none, as a test says it.
func modeOf(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return err.Error()
	}
	return info.Mode().String()
}

// unixModes skips a test of the modes of files, which are Unix's.
func unixModes(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the modes of files are Unix's")
	}
}

// link makes a link at path to target, or skips the test where the system makes none.
func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("no links: %v", err)
	}
}

func TestWriteFileReplacesTheFileAndLeavesNothingElse(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "settings.json")
	for _, content := range []string{"first\n", "", "the second, longer than the first\n"} {
		if err := WriteFile(path, []byte(content), Options{}); err != nil {
			t.Fatal(err)
		}
		if got := read(path); got != content {
			t.Errorf("the file holds %q, want %q", got, content)
		}
		if found := names(t, directory); !slices.Equal(found, []string{"settings.json"}) {
			t.Errorf("the folder holds %v, want the file alone", found)
		}
	}
}

// Until Commit the file is the old one; what Discard drops leaves no trace.
func TestTheFileChangesOnlyWhenTheNewOneIsCommitted(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "gateway.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := Create(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("half of the new")); err != nil {
		t.Fatal(err)
	}
	if got := read(path); got != "old" {
		t.Errorf("while it is written the file holds %q", got)
	}
	file.Discard()
	file.Discard()
	if got := read(path); got != "old" {
		t.Errorf("after Discard the file holds %q", got)
	}
	if found := names(t, directory); !slices.Equal(found, []string{"gateway.json"}) {
		t.Errorf("the folder holds %v", found)
	}
	if err := file.Commit(); !errors.Is(err, errDone) {
		t.Errorf("a discarded file was committed: %v", err)
	}
	if got := read(path); got != "old" {
		t.Errorf("the file holds %q", got)
	}
}

// What a crash would leave behind of a new file is no file of the kind of the file: a partial download is no package.
func TestTheNewFileIsNoFileOfTheKindOfTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vfox-plus_0.2.0_amd64.deb")
	file, err := Create(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer file.Discard()
	name := filepath.Base(file.Name())
	if !strings.HasPrefix(name, ".vfox-plus_0.2.0_amd64.deb-") || filepath.Ext(name) != ".tmp" || filepath.Dir(file.Name()) != filepath.Dir(path) {
		t.Errorf("the new file is %s", file.Name())
	}
}

// A program is run from the new file before it replaces the old one: it is whole, closed, executable and named as a
// program, and the old one is as it was until Commit.
func TestANewProgramCanBeRunBeforeItReplacesTheOldOne(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "vfox.exe")
	if err := os.WriteFile(path, []byte("old program"), 0o700); err != nil { //nolint:gosec // A program of the test.
		t.Fatal(err)
	}
	file, err := Create(path, Options{Perm: 0o755, Pattern: ".vfox-plus-*" + filepath.Ext(path)})
	if err != nil {
		t.Fatal(err)
	}
	defer file.Discard()
	if _, err := file.Write([]byte("new program")); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(file.Name())
	if !strings.HasPrefix(name, ".vfox-plus-") || filepath.Ext(name) != ".exe" {
		t.Errorf("the new program is %s, which Windows does not run", name)
	}
	if got := read(file.Name()); got != "new program" {
		t.Errorf("the new program holds %q", got)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(file.Name()); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("the new program is %s, want -rwxr-xr-x", modeOf(file.Name()))
		}
	}
	if _, err := file.Write([]byte("more")); err == nil {
		t.Error("a closed file took more")
	}
	if got := read(path); got != "old program" {
		t.Errorf("before Commit the program is %q", got)
	}
	if err := file.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := read(path); got != "new program" {
		t.Errorf("after Commit the program is %q", got)
	}
	file.Discard()
	if found := names(t, directory); !slices.Equal(found, []string{"vfox.exe"}) {
		t.Errorf("the folder holds %v", found)
	}
	if err := file.Commit(); !errors.Is(err, errDone) {
		t.Errorf("a file was committed twice: %v", err)
	}
}

// A file that a dotfile manager keeps elsewhere and links to is written through the link, which stays a link, and it
// keeps the mode that its owner gave it.
func TestAFileIsWrittenThroughItsLinkAndKeepsItsMode(t *testing.T) {
	unixModes(t)
	for name, makeLink := range map[string]func(t *testing.T, root, dotfile, path string){
		"a relative link": func(t *testing.T, _, _, path string) {
			link(t, filepath.Join("..", "dotfiles", "vfox-plus-settings.json"), path)
		},
		"an absolute link": func(t *testing.T, _, dotfile, path string) {
			link(t, dotfile, path)
		},
		"a link to a link": func(t *testing.T, root, dotfile, path string) {
			middle := filepath.Join(root, "middle.json")
			link(t, dotfile, middle)
			link(t, middle, path)
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dotfile := filepath.Join(root, "dotfiles", "vfox-plus-settings.json")
			path := filepath.Join(root, "config", "settings.json")
			for _, directory := range []string{filepath.Dir(dotfile), filepath.Dir(path)} {
				if err := os.MkdirAll(directory, 0o750); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(dotfile, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			// What a dotfile manager makes of a file: readable by the group and by others.
			if err := os.Chmod(dotfile, 0o664); err != nil { //nolint:gosec // A mode that writing has to keep.
				t.Fatal(err)
			}
			makeLink(t, root, dotfile, path)
			if err := WriteFile(path, []byte("new"), Options{KeepPerm: true}); err != nil {
				t.Fatal(err)
			}
			if !isLink(path) {
				t.Errorf("settings.json is not a link any more: %s", modeOf(path))
			}
			if got := read(dotfile); got != "new" {
				t.Errorf("the file of the dotfiles holds %q", got)
			}
			if info, err := os.Stat(dotfile); err != nil || info.Mode().Perm() != 0o664 {
				t.Errorf("the mode of the file is %s, want -rw-rw-r--", modeOf(dotfile))
			}
			// Nothing but the file and the link that were there is left behind, in either folder.
			for _, directory := range []string{filepath.Dir(dotfile), filepath.Dir(path)} {
				if found := names(t, directory); len(found) != 1 {
					t.Errorf("%s holds %v, want one entry", directory, found)
				}
			}
		})
	}
}

// A file keeps its mode where it is asked to, and a new one has the mode that is asked for, its owner's only by default.
func TestAFileKeepsItsModeAndANewOneHasTheModeThatIsAskedFor(t *testing.T) {
	unixModes(t)
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := WriteFile(path, []byte("{}"), Options{KeepPerm: true}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("a new file is %s, want -rw-------", modeOf(path))
	}
	for _, mode := range []os.FileMode{0o640, 0o644, 0o400} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if err := WriteFile(path, []byte(mode.String()), Options{KeepPerm: true}); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode || read(path) != mode.String() {
			t.Errorf("%v: the file was written as %s, holding %q", mode, modeOf(path), read(path))
		}
	}
	// Without KeepPerm the file has the mode that is asked for, whatever it had: a secret is its owner's only again.
	for _, perm := range []os.FileMode{0, 0o755, 0o700} {
		if err := WriteFile(path, nil, Options{Perm: perm}); err != nil {
			t.Fatal(err)
		}
		want := perm
		if want == 0 {
			want = 0o600
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%v: the file was written as %s", perm, modeOf(path))
		}
	}
	fresh := filepath.Join(filepath.Dir(path), "cloudflared")
	if err := WriteFile(fresh, nil, Options{Perm: 0o700, KeepPerm: true}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(fresh); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("a new file that keeps no mode is %s, want -rwx------", modeOf(fresh))
	}
}

// A link that leads nowhere yet, such as one to a file that the dotfiles do not have yet, is written through as well:
// the file that it names is made.
func TestALinkThatLeadsNowhereYetMakesItsFile(t *testing.T) {
	root := t.TempDir()
	dotfile := filepath.Join(root, "dotfiles", "vfox-plus-settings.json")
	path := filepath.Join(root, "config", "settings.json")
	for _, directory := range []string{filepath.Dir(dotfile), filepath.Dir(path)} {
		if err := os.MkdirAll(directory, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	link(t, dotfile, path)
	if err := WriteFile(path, []byte("new"), Options{KeepPerm: true}); err != nil {
		t.Fatal(err)
	}
	if !isLink(path) {
		t.Errorf("settings.json is not a link any more: %s", modeOf(path))
	}
	if got := read(dotfile); got != "new" {
		t.Errorf("the file that the link names holds %q", got)
	}
}

// A ".." in a link leaves the folder that the link before it leads to, as the system walks it, and not the one that
// holds that link: the file that is written is the one that is read through the path.
func TestADotDotAfterALinkedFolderIsWalkedAsTheSystemDoes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows takes a .. of a path as it is written, before it follows any link")
	}
	// The layout: dotfiles/current is a link to versions/v2, so that dotfiles/current/.. is dotfiles/versions.
	layout := func(t *testing.T) (root, real string) {
		t.Helper()
		root = t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "dotfiles", "versions", "v2"), 0o700); err != nil {
			t.Fatal(err)
		}
		link(t, filepath.Join("versions", "v2"), filepath.Join(root, "dotfiles", "current"))
		return root, filepath.Join(root, "dotfiles", "versions", "settings.json")
	}
	// Written out: filepath.Join would take the ".." away.
	up := "current/../settings.json"
	for name, makeLink := range map[string]func(t *testing.T, root, path string){
		"a relative link": func(t *testing.T, _, path string) {
			link(t, "dotfiles"+string(filepath.Separator)+up, path)
		},
		"an absolute link": func(t *testing.T, root, path string) {
			link(t, root+string(filepath.Separator)+"dotfiles"+string(filepath.Separator)+up, path)
		},
		"a link in a linked folder": func(t *testing.T, root, path string) {
			// config is a link to dotfiles/current, and the link in it goes up from there.
			link(t, filepath.Join("dotfiles", "current"), filepath.Join(root, "config"))
			link(t, ".."+string(filepath.Separator)+"settings.json", filepath.Join(root, "config", "settings.json"))
			link(t, filepath.Join("config", "settings.json"), path)
		},
	} {
		for file, existing := range map[string]bool{"to a file": true, "to no file yet": false} {
			t.Run(name+" "+file, func(t *testing.T) {
				root, real := layout(t)
				path := filepath.Join(root, "settings.json")
				makeLink(t, root, path)
				if existing {
					if err := os.WriteFile(real, []byte("old"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := WriteFile(path, []byte("new"), Options{KeepPerm: true}); err != nil {
					t.Fatal(err)
				}
				if got := read(path); got != "new" {
					t.Errorf("read through the link, the file holds %q", got)
				}
				if got := read(real); got != "new" {
					t.Errorf("%s holds %q", real, got)
				}
				if found := names(t, filepath.Join(root, "dotfiles")); !slices.Equal(found, []string{"current", "versions"}) {
					t.Errorf("a file was made beside the link of the folder: %v", found)
				}
			})
		}
	}
}

// A link through a folder that does not exist and back out of it leads to no file, as the system says it, and nothing
// that it does not lead to is written, such as the file whose name is left once the two are taken away.
func TestADotDotOutOfAFolderThatIsNotThereLeadsToNoFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows takes a .. of a path as it is written")
	}
	for _, up := range []string{"missing/../real.json", "missing/sub/../../real.json", "missing/..", "./missing/../real.json"} {
		for _, absolute := range []bool{false, true} {
			directory := t.TempDir()
			real := filepath.Join(directory, "real.json")
			if err := os.WriteFile(real, []byte("kept"), 0o600); err != nil {
				t.Fatal(err)
			}
			target := up
			if absolute {
				// Written out: filepath.Join would take the ".." away.
				target = directory + "/" + up
			}
			path := filepath.Join(directory, "settings.json")
			link(t, target, path)
			if err := WriteFile(path, []byte("new"), Options{DirPerm: 0o700}); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("writing through a link to %s: %v, want that there is no such file", target, err)
			}
			if got := read(real); got != "kept" {
				t.Errorf("a link to %s changed real.json, which it does not lead to, to %q", target, got)
			}
			if found := names(t, directory); !slices.Equal(found, []string{"real.json", "settings.json"}) {
				t.Errorf("writing through a link to %s made %v", target, found)
			}
		}
	}
}

// A link that leads to itself is no file to write.
func TestALinkThatLeadsToItselfIsNoFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	link(t, path, path)
	if err := WriteFile(path, []byte("new"), Options{}); err == nil {
		t.Error("expected an error")
	}
}

// A program that a link stands for is replaced with a file, and the copy that the link leads to stays as it is.
func TestReplaceLinkReplacesTheLinkAndNotItsFile(t *testing.T) {
	root := t.TempDir()
	managed := filepath.Join(root, "Cellar", "vfox")
	path := filepath.Join(root, "bin", "vfox")
	for _, directory := range []string{filepath.Dir(managed), filepath.Dir(path)} {
		if err := os.MkdirAll(directory, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(managed, []byte("the copy of the package manager"), 0o600); err != nil {
		t.Fatal(err)
	}
	link(t, managed, path)
	if err := WriteFile(path, []byte("new program"), Options{Perm: 0o755, ReplaceLink: true}); err != nil {
		t.Fatal(err)
	}
	if isLink(path) {
		t.Error("the program is still a link")
	}
	if got := read(path); got != "new program" {
		t.Errorf("the program holds %q", got)
	}
	if got := read(managed); got != "the copy of the package manager" {
		t.Errorf("the copy that the link led to holds %q", got)
	}
}

// The folders that are missing are made only where they are asked for, with the mode that is asked for.
func TestTheMissingFoldersAreMadeOnlyWhereTheyAreAskedFor(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config", "vfox-plus", "settings.json")
	if err := WriteFile(path, []byte("new"), Options{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file of a missing folder: %v", err)
	}
	if err := WriteFile(path, []byte("new"), Options{DirPerm: 0o700}); err != nil {
		t.Fatal(err)
	}
	if got := read(path); got != "new" {
		t.Errorf("the file holds %q", got)
	}
	if runtime.GOOS != "windows" {
		for _, directory := range []string{filepath.Dir(path), filepath.Dir(filepath.Dir(path))} {
			if info, err := os.Stat(directory); err != nil || info.Mode().Perm() != 0o700 {
				t.Errorf("%s is %s, want drwx------", directory, modeOf(directory))
			}
		}
	}
}

// A file that cannot be replaced, as a folder, stays as it is, and the new one goes.
func TestAFileThatCannotBeReplacedStaysAsItIs(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "settings.json")
	if err := os.MkdirAll(filepath.Join(path, "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte("new"), Options{}); err == nil {
		t.Error("a folder was replaced")
	}
	if found := names(t, directory); !slices.Equal(found, []string{"settings.json"}) {
		t.Errorf("the folder holds %v", found)
	}
	if found := names(t, path); !slices.Equal(found, []string{"inside"}) {
		t.Errorf("the folder that was not replaced holds %v", found)
	}
}

// What another program holds back is tried again, with longer pauses, until it lets go or the time is up; any other
// failure is final at once.
func TestARenameThatIsHeldBackIsTriedAgainForAWhile(t *testing.T) {
	errHeld, errOther := errors.New("held"), errors.New("other")
	transient := func(err error) bool { return errors.Is(err, errHeld) }
	for name, c := range map[string]struct {
		answers  []error
		want     error
		attempts int
	}{
		"held for a moment": {[]error{errHeld, errHeld, errHeld, nil}, nil, 4},
		"another failure":   {[]error{errHeld, errOther, nil}, errOther, 2},
		"free at once":      {[]error{nil}, nil, 1},
	} {
		attempts := 0
		var pauses []time.Duration
		err := retry(func() error {
			attempts++
			return c.answers[attempts-1]
		}, transient, time.Second, func(pause time.Duration) { pauses = append(pauses, pause) })
		if !errors.Is(err, c.want) || attempts != c.attempts || len(pauses) != attempts-1 {
			t.Errorf("%s: %v after %d attempts and the pauses %v", name, err, attempts, pauses)
		}
	}
	attempts := 0
	var waited time.Duration
	var pauses []time.Duration
	err := retry(func() error {
		attempts++
		return errHeld
	}, transient, 2*time.Second, func(pause time.Duration) {
		pauses = append(pauses, pause)
		waited += pause
	})
	if !errors.Is(err, errHeld) || waited < 2*time.Second || waited > 2*time.Second+200*time.Millisecond {
		t.Errorf("a file that stays held: %v after %d attempts, waiting %v", err, attempts, waited)
	}
	for i := 1; i < len(pauses); i++ {
		if pauses[i] < pauses[i-1] || pauses[i] > 200*time.Millisecond {
			t.Errorf("the pauses are %v", pauses)
			break
		}
	}
}
