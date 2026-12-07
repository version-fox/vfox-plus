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

package core

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/gofrs/flock"
)

// lockRetryDelay is how long a wait for the lock sleeps between two tries.
//
// The system calls that wait for a lock (flock(2), LockFileEx) cannot be
// interrupted, so a wait that can be given up asks for the lock without waiting,
// and asks again.
const lockRetryDelay = 50 * time.Millisecond

// DataLockName is the file of the lock that the tasks hold in each data directory
// of vfox that their commands change (see NewSharedLock). The tasks that run in
// another environment take it there, with flock(1) (see package env).
const DataLockName = ".vfox-plus.lock"

// ProcessLock serializes state-changing vfox commands across processes.
//
// The task queue runs one command at a time, but only within its own process.
// The applications of two users, a second one of the same user with other
// settings, the end-to-end tests, or an environment that is this machine seen
// another way, such as an SSH host that is localhost, can change one vfox data
// directory at the same time, and vfox itself does not lock it. A task of the
// computer therefore holds a lock in each data directory of vfox that its command
// may change (DataLockName, a shared lock), and then the lock of the computer
// next to the settings (`tasks.lock`, which is all that a vfox-plus from before
// the locks of the data directories takes), while its process runs, so that
// concurrent installs, uses and removals cannot corrupt `.vfox.toml` or the
// symlinks. A task of another environment holds the lock of the environment next
// to the settings, and then the locks of the data directories there, which the
// wrapper that runs vfox takes with flock(1) (see package env). Every task takes
// them in the same order, so that two tasks never wait for each other.
// The lock is advisory and released when the holder dies, so a crashed
// process never wedges the others; pass an empty path to disable it.
//
// It is a lock on a file (flock on Linux and macOS, LockFileEx on Windows, through
// github.com/gofrs/flock), so it is held by the value that took it, and a second
// value on the same path waits for the first even in the same process. A value is
// for one goroutine at a time.
type ProcessLock struct {
	path string
	// shared reports a lock in a folder that other users may use too (see
	// NewSharedLock).
	shared bool
	lock   *flock.Flock
}

// NewProcessLock creates a lock on path, a file of the user's own. The file, and
// the folders of it that are missing, are made on first use.
func NewProcessLock(path string) *ProcessLock {
	return &ProcessLock{path: path}
}

// NewSharedLock creates a lock on path in a folder that other users may share,
// such as a vfox data directory that two users use. The folder is not made: a
// task has nothing to protect in one that is not there.
//
// The file is made as writable as its folder is, whatever the umask of the user
// who makes it, so that whoever may change the folder may open the file of
// another user for writing. A file that the user may not open for writing, made
// by another user with a mode that keeps it to them, is locked open for reading:
// flock(2) and LockFileEx lock what is open for reading too, though a lock that
// flock emulates with locks on byte ranges, as over NFS, does not.
func NewSharedLock(path string) *ProcessLock {
	return &ProcessLock{path: path, shared: true}
}

// Lock takes the lock, waiting while another process holds it, for as long as that
// takes. LockContext is the way to stop waiting.
func (l *ProcessLock) Lock() error {
	return l.LockContext(context.Background())
}

// LockContext takes the lock, waiting while another process holds it, until ctx
// ends: then it gives up with the error of ctx, holding nothing, so that what waits
// for another process can be cancelled. A context that has ended already is not
// tried: the lock stays free for the next one.
func (l *ProcessLock) LockContext(ctx context.Context) error {
	if l.shared {
		return l.lockShared(ctx)
	}
	// The lock lies in the folder of the settings, which nothing else makes before
	// the settings are saved for the first time: the file is made by the lock, and
	// its folder here.
	if err := os.MkdirAll(filepath.Dir(l.path), 0o750); err != nil {
		return err
	}
	// The file is opened for writing, as it always was: where flock is emulated with
	// locks on byte ranges, as over NFS, an exclusive lock needs a file that is.
	return l.take(ctx, flock.New(l.path, flock.SetFlag(os.O_CREATE|os.O_RDWR)))
}

// lockShared is LockContext for a shared lock.
func (l *ProcessLock) lockShared(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := makeShared(l.path); err != nil {
		return err
	}
	err := l.take(ctx, flock.New(l.path, flock.SetFlag(os.O_RDWR)))
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		// A file of another user that this one may only read, or a file system
		// that is mounted read-only.
		err = l.take(ctx, flock.New(l.path, flock.SetFlag(os.O_RDONLY)))
	}
	return err
}

// take waits for lock until ctx ends, asking every lockRetryDelay, and keeps it
// once it has it.
func (l *ProcessLock) take(ctx context.Context, lock *flock.Flock) error {
	// It returns without an error only when it has the lock.
	if _, err := lock.TryLockContext(ctx, lockRetryDelay); err != nil {
		return err
	}
	l.lock = lock
	return nil
}

// makeShared makes the file of a shared lock where it is missing, readable by
// everyone and writable by those who may write its folder.
func makeShared(path string) error {
	folder, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return err
	}
	mode := SharedLockMode(folder.Mode())
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode) //nolint:gosec // The lock in a data directory of vfox.
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// The umask took from the mode what the other users of the folder need: only
	// the one who made the file may give it back.
	err = file.Chmod(mode)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

// SharedLockMode is the mode of the file of a shared lock in a folder of mode
// folder: readable by everyone, and writable by the group, or by everyone, where
// they may write the folder.
func SharedLockMode(folder fs.FileMode) fs.FileMode {
	return 0o644 | folder.Perm()&0o022
}

// Unlock releases the lock. Unlocking an unlocked lock does nothing.
func (l *ProcessLock) Unlock() {
	if l.lock != nil {
		_ = l.lock.Unlock()
		l.lock = nil
	}
}
