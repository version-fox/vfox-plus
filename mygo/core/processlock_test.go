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
	"sync"
	"testing"
	"time"
)

func TestProcessLockSerializes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.lock")
	first := NewProcessLock(path)
	if err := first.Lock(); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	acquired := make(chan struct{})
	done := make(chan struct{})
	go func() {
		second := NewProcessLock(path)
		defer close(done)
		close(started)
		if err := second.Lock(); err != nil {
			t.Error(err)
			return
		}
		close(acquired)
		second.Unlock()
	}()
	<-started
	select {
	case <-acquired:
		t.Fatal("second lock acquired while the first is held")
	case <-time.After(200 * time.Millisecond):
	}
	first.Unlock()
	<-acquired
	<-done
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

// The lock of the tasks lies in the folder of the settings, which a fresh
// installation does not have yet.
func TestProcessLockMakesItsFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "home", ".config", "vfox-plus", "tasks.lock")
	lock := NewProcessLock(path)
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	lock.Unlock()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	// A folder that cannot be made, since a file is in its place, says so.
	blocked := filepath.Join(path, "tasks.lock")
	if err := NewProcessLock(blocked).Lock(); err == nil {
		t.Errorf("locked %s, whose folder is a file", blocked)
	}
}

func TestProcessLockUnlockTwice(t *testing.T) {
	lock := NewProcessLock(filepath.Join(t.TempDir(), "tasks.lock"))
	lock.Unlock()
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	lock.Unlock()
	lock.Unlock()
}

func TestProcessLockConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.lock")
	var mu sync.Mutex
	inside := 0
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lock := NewProcessLock(path)
			if err := lock.Lock(); err != nil {
				t.Error(err)
				return
			}
			defer lock.Unlock()
			mu.Lock()
			inside++
			if inside != 1 {
				t.Error("two holders inside the lock")
			}
			mu.Unlock()
			mu.Lock()
			inside--
			mu.Unlock()
		}()
	}
	wg.Wait()
}

// heldBy returns a lock on path that the test holds, as another process does.
func heldBy(t *testing.T, path string) *ProcessLock {
	t.Helper()
	holder := NewProcessLock(path)
	if err := holder.Lock(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(holder.Unlock)
	return holder
}

// How long isHeld waits, where the test expects the lock to be held and where it
// expects it free. A lock that is free is taken at once, however long the wait, so
// the wait for one that is held is as short as a test can bear, and the one for a
// lock that should be free long enough for a computer that is slow to get to it.
const (
	expectedHeld = 300 * time.Millisecond
	expectedFree = 5 * time.Second
)

// isHeld reports whether the lock on path is taken by another, which it is told
// when wait has passed: a lock that is free is taken at once, and given back.
func isHeld(t *testing.T, path string, wait time.Duration) bool {
	t.Helper()
	return isHeldAgainst(t, NewProcessLock(path), wait)
}

// isHeldAgainst is isHeld, which asks with probe.
func isHeldAgainst(t *testing.T, probe *ProcessLock, wait time.Duration) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	err := probe.LockContext(ctx)
	if err == nil {
		probe.Unlock()
		return false
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	return true
}

// What waits for the lock can be cancelled: LockContext gives up with the error of
// its context, whenever that ends, and holds nothing then.
func TestProcessLockContextGivesUpWhenItsContextEnds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.lock")
	holder := heldBy(t, path)

	cancelled, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- NewProcessLock(path).LockContext(cancelled) }()
	select {
	case err := <-result:
		t.Fatalf("LockContext returned (%v) while the lock is held", err)
	case <-time.After(200 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v, want the cancellation", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("LockContext does not give up when its context is cancelled")
	}

	// A deadline ends it too.
	timed, stop := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer stop()
	if err := NewProcessLock(path).LockContext(timed); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want the deadline", err)
	}

	// It held nothing when it gave up: the holder is still the one that has the lock,
	// and the next one has it once the holder lets go.
	if !isHeld(t, path, expectedHeld) {
		t.Fatal("the lock of the holder was lost")
	}
	holder.Unlock()
	if isHeld(t, path, expectedFree) {
		t.Error("a wait that gave up still holds the lock")
	}
}

// The wait takes the lock once the holder lets go, within a moment, and then holds it.
func TestProcessLockContextTakesTheLockWhenItIsReleased(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.lock")
	holder := heldBy(t, path)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	waiter := NewProcessLock(path)
	result := make(chan error, 1)
	go func() { result <- waiter.LockContext(ctx) }()
	time.Sleep(150 * time.Millisecond)
	holder.Unlock()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the wait does not take the lock that was released")
	}
	if !isHeld(t, path, expectedHeld) {
		t.Error("the wait returned without the lock")
	}
	waiter.Unlock()
	if isHeld(t, path, expectedFree) {
		t.Error("the lock is still held after Unlock")
	}
}

// A context that has ended is not tried, so a task that was cancelled before it
// asked does not take a lock that is free, and the next one finds it so.
func TestProcessLockContextDoesNotTakeAFreeLockWhenItsContextEnded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.lock")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lock := NewProcessLock(path)
	if err := lock.LockContext(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want the cancellation", err)
	}
	if isHeld(t, path, expectedFree) {
		t.Error("the lock was taken by a context that had ended")
	}
	lock.Unlock()
}

// The lock of a data directory of vfox, which the users of the directory share,
// excludes another one on the same file, and its wait ends with its context.
func TestSharedLockSerializes(t *testing.T) {
	path := filepath.Join(t.TempDir(), DataLockName)
	first := NewSharedLock(path)
	if err := first.Lock(); err != nil {
		t.Fatal(err)
	}
	if !isHeldAgainst(t, NewSharedLock(path), expectedHeld) {
		t.Fatal("a second shared lock was taken while the first is held")
	}
	// What waits for it can be cancelled, and holds nothing then.
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := NewSharedLock(path).LockContext(cancelled); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want the cancellation", err)
	}
	first.Unlock()
	if isHeldAgainst(t, NewSharedLock(path), expectedFree) {
		t.Error("the shared lock is still held after Unlock")
	}
}

// A data directory that is not there is not made by its lock: vfox makes it, and
// the lock says that it is not there.
func TestSharedLockDoesNotMakeItsFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "missing")
	err := NewSharedLock(filepath.Join(folder, DataLockName)).Lock()
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v, want that the folder is not there", err)
	}
	if _, err := os.Stat(folder); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the lock made its folder: %v", err)
	}
}
