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

//go:build !windows

package core

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// The file of the lock of a data directory is as writable as the directory,
// whatever the umask of the user who made it: the other users who may change the
// directory may open it for writing, as an exclusive lock over NFS needs.
func TestTheFileOfASharedLockIsAsWritableAsItsFolder(t *testing.T) {
	// The umask of a user who keeps every file to themselves. The tests of the
	// package that change files do not run beside this one.
	defer syscall.Umask(syscall.Umask(0o077))
	for _, c := range []struct {
		folder, file fs.FileMode
	}{
		{0o755, 0o644},
		{0o775, 0o664},
		// A folder of a group, whose files take its group.
		{0o775 | fs.ModeSetgid, 0o664},
		{0o777, 0o666},
		{0o777 | fs.ModeSticky, 0o666},
		{0o700, 0o644},
	} {
		folder := filepath.Join(t.TempDir(), "vfox")
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(folder, c.folder); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(folder, DataLockName)
		lock := NewSharedLock(path)
		if err := lock.Lock(); err != nil {
			t.Fatal(err)
		}
		lock.Unlock()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != c.file {
			t.Errorf("in a folder of mode %v the file has the mode %v, want %v", c.folder, info.Mode().Perm(), c.file)
		}
	}
	// A file that is there keeps its mode.
	folder := t.TempDir()
	path := filepath.Join(folder, DataLockName)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	lock := NewSharedLock(path)
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	lock.Unlock()
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file that was there is %v, %v", info, err)
	}
}

// A file that another user made, which this one may read and not write, is locked
// open for reading, and the lock excludes the others all the same.
func TestASharedLockTakesAFileThatItsUserMayOnlyRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write any file")
	}
	path := filepath.Join(t.TempDir(), DataLockName)
	if err := os.WriteFile(path, nil, 0o444); err != nil { //nolint:gosec // G306: a file that its user may only read is what the test is about.
		t.Fatal(err)
	}
	first := NewSharedLock(path)
	if err := first.Lock(); err != nil {
		t.Fatalf("the file that may only be read is not locked: %v", err)
	}
	if !isHeldAgainst(t, NewSharedLock(path), expectedHeld) {
		t.Error("a second lock was taken while the first one holds the file")
	}
	first.Unlock()
	if isHeldAgainst(t, NewSharedLock(path), expectedFree) {
		t.Error("the lock is still held after Unlock")
	}
}

// withoutFolderLocks plays a file system that does not lock folders, as flock(2)
// says it for such a one.
func withoutFolderLocks(t *testing.T) {
	t.Helper()
	before := flockDescriptor
	flockDescriptor = func(int, int) error { return syscall.EBADF }
	t.Cleanup(func() { flockDescriptor = before })
}

// Where a folder cannot be locked, the file beside it is, named after the folder
// as the system resolves it, and nothing is written into the folder.
func TestADataDirectoryThatCannotBeLockedIsLockedBesideIt(t *testing.T) {
	withoutFolderLocks(t)
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(parent, "sdks")
	if err := os.Mkdir(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(directory, link); err != nil {
		t.Fatal(err)
	}
	lock := NewDataDirectoryLock(link, false)
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	beside := directory + DataLockName
	if _, err := os.Stat(beside); err != nil {
		t.Errorf("no file beside the folder: %v", err)
	}
	if !isHeldAgainst(t, NewSharedLock(beside), expectedHeld) {
		t.Error("the file beside the folder is not locked")
	}
	if !isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedHeld) {
		t.Error("the folder is locked apart from the link to it")
	}
	if found := entries(t, directory); len(found) != 0 {
		t.Errorf("the lock wrote into the folder: %q", found)
	}
	lock.Unlock()
	if isHeldAgainst(t, NewSharedLock(beside), expectedFree) {
		t.Error("the file beside the folder is still locked after Unlock")
	}
}

// A folder that its user may not read cannot be locked itself, and is beside it.
func TestADataDirectoryThatItsUserMayNotReadIsLockedBesideIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may read any folder")
	}
	parent := t.TempDir()
	directory := filepath.Join(parent, "sdks")
	if err := os.Mkdir(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(directory, 0o333); err != nil { //nolint:gosec // G302: a folder that its user may not read is what the test is about.
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(directory, 0o750) }) //nolint:gosec // G302: the mode of a temporary folder, so that it can be removed.
	lock := NewDataDirectoryLock(directory, false)
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	defer lock.Unlock()
	if !isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedHeld) {
		t.Error("a second lock was taken while the first is held")
	}
}

// Where neither the folder can be locked nor a file made beside it, as in a
// folder that the user may not write, the lock says why, and a folder of vfox,
// which holds a lock inside, is locked all the same.
func TestADataDirectoryThatCannotBeLockedAtAll(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write any folder")
	}
	withoutFolderLocks(t)
	parent := t.TempDir()
	directory := filepath.Join(parent, "vfox")
	if err := os.Mkdir(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o555); err != nil { //nolint:gosec // G302: a folder that its user may not write is what the test is about.
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o750) }) //nolint:gosec // G302: the mode of a temporary folder, so that it can be removed.
	err := NewDataDirectoryLock(directory, false).Lock()
	if !errors.Is(err, syscall.EBADF) || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("got %v, want why neither the folder nor the file beside it is locked", err)
	}
	own := NewDataDirectoryLock(directory, true)
	if err := own.Lock(); err != nil {
		t.Fatalf("a folder of vfox is not locked inside: %v", err)
	}
	defer own.Unlock()
	if !isHeldAgainst(t, NewSharedLock(filepath.Join(directory, DataLockName)), expectedHeld) {
		t.Error("the file inside is not locked")
	}
	// The root of a file system has no folder beside it.
	if err := NewDataDirectoryLock("/", false).Lock(); !errors.Is(err, syscall.EBADF) {
		t.Errorf("the root: %v", err)
	}
	if _, err := os.Stat("/" + DataLockName); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file was made in the root: %v", err)
	}
}

// A folder of vfox, which holds a lock inside, has none made beside it, in the
// home folder or wherever it is.
func TestAFolderOfVfoxIsNotLockedBesideIt(t *testing.T) {
	parent := t.TempDir()
	directory := filepath.Join(parent, ".vfox")
	if err := os.Mkdir(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	lock := NewDataDirectoryLock(directory, true)
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	defer lock.Unlock()
	if found := entries(t, parent); len(found) != 1 {
		t.Errorf("the lock made a file beside the folder: %q", found)
	}
}

// Where the file beside the folder of the installations cannot be made, or
// locked, the lock on the folder is all, and the task runs; a file that is there
// already, made by one who may write the folder that holds it, is locked.
func TestTheFileBesideTheInstallationsWhereTheirParentMayNotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write any folder")
	}
	parent := t.TempDir()
	directory := filepath.Join(parent, "sdks")
	if err := os.Mkdir(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	writable := func(mode os.FileMode) {
		if err := os.Chmod(parent, mode); err != nil { //nolint:gosec // G302: a folder that its user may not write is what the test is about.
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { writable(0o750) })
	locked := func(when string) {
		t.Helper()
		lock := NewDataDirectoryLock(directory, false)
		if err := lock.Lock(); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		defer lock.Unlock()
		if !isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedHeld) {
			t.Errorf("%s: a second lock was taken while the first is held", when)
		}
	}

	writable(0o555)
	locked("a file cannot be made")
	if _, err := os.Stat(directory + DataLockName); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is there: %v", err)
	}

	writable(0o750)
	elsewhere := NewSharedLock(directory + DataLockName)
	if err := elsewhere.Lock(); err != nil {
		t.Fatal(err)
	}
	writable(0o555)
	if !isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedHeld) {
		t.Error("a file that is there is not locked")
	}
	elsewhere.Unlock()

	if err := os.Chmod(directory+DataLockName, 0); err != nil {
		t.Fatal(err)
	}
	locked("the file cannot be opened")
}

// A data directory that the user may not write, with no lock in it, cannot be
// locked, and says why: the queue lets the command run without that lock.
func TestASharedLockInAFolderThatItsUserMayNotWrite(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write any folder")
	}
	folder := t.TempDir()
	if err := os.Chmod(folder, 0o555); err != nil { //nolint:gosec // G302: a folder that its user may not write is what the test is about.
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) }) //nolint:gosec // G302: the mode of a temporary folder, so that it can be removed.
	path := filepath.Join(folder, DataLockName)
	if err := NewSharedLock(path).Lock(); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("got %v, want that the folder may not be written", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the lock is there: %v", err)
	}
}
