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
