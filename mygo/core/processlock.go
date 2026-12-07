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
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

// lockRetryDelay is how long a wait for the lock sleeps between two tries.
//
// The system calls that wait for a lock (flock(2), LockFileEx) cannot be
// interrupted, so a wait that can be given up asks for the lock without waiting,
// and asks again.
const lockRetryDelay = 50 * time.Millisecond

// ProcessLock serializes state-changing vfox commands across processes.
//
// The task queue runs one command at a time, but only within its own process:
// one application runs for each user, yet two users, or the end-to-end tests,
// can share a vfox data directory, and vfox itself does not lock it. Every task
// therefore holds this lock on `tasks.lock` next to the settings while its
// process runs, so concurrent installs, uses and removals in different
// processes still cannot corrupt `.vfox.toml` or the symlinks.
// The lock is advisory and released when the holder dies, so a crashed
// process never wedges the others; pass an empty path to disable it.
//
// It is a lock on a file (flock on Linux and macOS, LockFileEx on Windows, through
// github.com/gofrs/flock), so it is held by the value that took it, and a second
// value on the same path waits for the first even in the same process. A value is
// for one goroutine at a time.
type ProcessLock struct {
	path string
	lock *flock.Flock
}

// NewProcessLock creates a lock on path. The file, and the folders of it that are
// missing, are made on first use.
func NewProcessLock(path string) *ProcessLock {
	return &ProcessLock{path: path}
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
	// The lock lies in the folder of the settings, which nothing else makes before
	// the settings are saved for the first time: the file is made by the lock, and
	// its folder here.
	if err := os.MkdirAll(filepath.Dir(l.path), 0o750); err != nil {
		return err
	}
	// The file is opened for writing, as it always was: where flock is emulated with
	// locks on byte ranges, as over NFS, an exclusive lock needs a file that is.
	lock := flock.New(l.path, flock.SetFlag(os.O_CREATE|os.O_RDWR))
	// It asks again every lockRetryDelay until ctx ends, and returns without an error
	// only when it has the lock.
	if _, err := lock.TryLockContext(ctx, lockRetryDelay); err != nil {
		return err
	}
	l.lock = lock
	return nil
}

// Unlock releases the lock. Unlocking an unlocked lock does nothing.
func (l *ProcessLock) Unlock() {
	if l.lock != nil {
		_ = l.lock.Unlock()
		l.lock = nil
	}
}
