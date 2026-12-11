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
	"syscall"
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

// entries are the names of what is in directory.
func entries(t *testing.T, directory string) []string {
	t.Helper()
	found, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range found {
		names = append(names, entry.Name())
	}
	return names
}

// The lock of a folder of installations, which `vfox migrate` refuses to move
// with anything in it that vfox did not put there, writes nothing into it, and
// excludes another one of the same folder, by any path to it.
func TestADataDirectoryLockWritesNothingIntoTheFolder(t *testing.T) {
	useMachineLocks(t)
	directory := filepath.Join(t.TempDir(), "sdks")
	if err := os.Mkdir(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	first := NewDataDirectoryLock(directory, false)
	if err := first.Lock(); err != nil {
		t.Fatal(err)
	}
	if !isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedHeld) {
		t.Fatal("a second lock of the folder was taken while the first is held")
	}
	if found := entries(t, directory); len(found) != 0 {
		t.Errorf("the lock wrote into the folder: %q", found)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(directory, link); err == nil && !isHeldAgainst(t, NewDataDirectoryLock(link, false), expectedHeld) {
		t.Error("a link to the folder is locked apart from it")
	}
	first.Unlock()
	first.Unlock()
	if isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedFree) {
		t.Error("the folder is still locked after Unlock")
	}
}

// A folder of vfox holds a lock inside as well, and a lock of the folder takes
// it whether or not the other takes the file: what the directory is for one task
// is not what it is for another.
func TestADataDirectoryLockOfAFolderOfVfoxHoldsTheFileInsideToo(t *testing.T) {
	useMachineLocks(t)
	directory := t.TempDir()
	inside := filepath.Join(directory, DataLockName)
	own := NewDataDirectoryLock(directory, true)
	if err := own.Lock(); err != nil {
		t.Fatal(err)
	}
	if !isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedHeld) {
		t.Error("the folder is not locked for a task that keeps its installations there")
	}
	if !isHeldAgainst(t, NewSharedLock(inside), expectedHeld) {
		t.Error("the file inside is not locked")
	}
	own.Unlock()
	if isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedFree) || isHeldAgainst(t, NewSharedLock(inside), expectedFree) {
		t.Error("a lock is still held after Unlock")
	}
}

// A wait for either part gives up with its context, and holds nothing then.
func TestADataDirectoryLockHoldsNothingWhenItGivesUp(t *testing.T) {
	useMachineLocks(t)
	directory := t.TempDir()
	inside := filepath.Join(directory, DataLockName)
	for _, part := range []struct {
		name   string
		holder *ProcessLock
	}{
		{"the folder", NewDataDirectoryLock(directory, false)},
		{"the file inside", NewSharedLock(inside)},
	} {
		if err := part.holder.Lock(); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), expectedHeld)
		lock := NewDataDirectoryLock(directory, true)
		if err := lock.LockContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s is held: got %v", part.name, err)
		}
		cancel()
		part.holder.Unlock()
		if isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedFree) || isHeldAgainst(t, NewSharedLock(inside), expectedFree) {
			t.Errorf("%s is held: the lock that gave up holds a part still", part.name)
		}
	}
}

// The folder of the installations, in which nothing is made, is locked by the file
// beside it as well: another machine that shares it sees that file, and not the
// lock on the folder. A wait for the file that is given up holds nothing.
func TestTheFolderOfTheInstallationsIsLockedBesideItToo(t *testing.T) {
	useMachineLocks(t)
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(parent, "sdks")
	if err := os.Mkdir(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	beside := directory + DataLockName
	// A task of another machine holds the file, and nothing that this one sees of the folder.
	elsewhere := NewSharedLock(beside)
	if err := elsewhere.Lock(); err != nil {
		t.Fatal(err)
	}
	defer elsewhere.Unlock()
	lock := NewDataDirectoryLock(directory, false)
	defer lock.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), expectedHeld)
	defer cancel()
	if err := lock.LockContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want a wait for the file beside the folder", err)
	}
	elsewhere.Unlock()
	ctx, cancel = context.WithTimeout(context.Background(), expectedFree)
	defer cancel()
	if err := lock.LockContext(ctx); err != nil {
		t.Fatalf("the lock that gave up holds a part still: %v", err)
	}
	if !isHeldAgainst(t, NewSharedLock(beside), expectedHeld) {
		t.Error("the file beside the folder is not locked")
	}
	if found := entries(t, directory); len(found) != 0 {
		t.Errorf("the lock wrote into the folder: %q", found)
	}
	lock.Unlock()
	if isHeldAgainst(t, NewSharedLock(beside), expectedFree) {
		t.Error("the file beside the folder is still locked after Unlock")
	}
}

// The files beside the folders are taken once every folder is locked: one who
// holds such a file waits for no folder, so that two machines, which see the files
// and not each other's locks on folders, do not wait for each other. Giving up
// releases everything.
func TestTheFilesBesideAreTakenAfterEveryFolder(t *testing.T) {
	useMachineLocks(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, second := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, directory := range []string{first, second} {
		if err := os.Mkdir(directory, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if CompareDirectories(first, second) > 0 {
		first, second = second, first
	}
	// The installations are in the first folder, and the second is one of vfox.
	elsewhere := NewSharedLock(first + DataLockName)
	if err := elsewhere.Lock(); err != nil {
		t.Fatal(err)
	}
	defer elsewhere.Unlock()
	locks := []*ProcessLock{NewDataDirectoryLock(second, true), NewDataDirectoryLock(first, false)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- LockDataDirectories(ctx, locks, func(directory string, err error) {
			t.Errorf("%s was not locked: %v", directory, err)
		})
	}()
	inside := filepath.Join(second, DataLockName)
	for deadline := time.Now().Add(expectedFree); !isHeldAgainst(t, NewSharedLock(inside), 10*time.Millisecond); {
		if time.Now().After(deadline) {
			t.Fatal("the second folder is not locked while the file beside the first is waited for")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !isHeldAgainst(t, NewDataDirectoryLock(second, false), expectedHeld) {
		t.Error("the second folder itself is not locked")
	}
	select {
	case err := <-done:
		t.Fatalf("it did not wait for the file beside the first folder: %v", err)
	default:
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want that the context ended", err)
	}
	elsewhere.Unlock()
	for _, directory := range []string{first, second} {
		if isHeldAgainst(t, NewDataDirectoryLock(directory, true), expectedFree) {
			t.Errorf("%s is still held after giving up", directory)
		}
	}
}

// A data directory that is not there is not made by its lock, and nothing beside
// it either, nor beside a file in its place.
func TestADataDirectoryLockDoesNotMakeItsFolder(t *testing.T) {
	parent := t.TempDir()
	for _, inside := range []bool{false, true} {
		err := NewDataDirectoryLock(filepath.Join(parent, "missing"), inside).Lock()
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("got %v, want that the folder is not there", err)
		}
	}
	if found := entries(t, parent); len(found) != 0 {
		t.Errorf("the lock made %q", found)
	}
	file := filepath.Join(parent, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, inside := range []bool{false, true} {
		lock := NewDataDirectoryLock(file, inside)
		ctx, cancel := context.WithTimeout(context.Background(), expectedFree)
		if err := lock.LockContext(ctx); !errors.Is(err, syscall.ENOTDIR) {
			t.Errorf("got %v, want that it is no folder", err)
		}
		cancel()
		lock.Unlock()
	}
	if found := entries(t, parent); len(found) != 1 {
		t.Errorf("the lock made a file beside a file: %q", found)
	}
}

// useMachineLocks keeps the files that stand for folders where the system locks none (see lockOnMachine) in a folder of
// the test, which it returns: on Windows, those of %ProgramData% are the ones of the computer. A system that locks
// folders makes none, unless the test plays one that does not (withoutFolderLocks).
func useMachineLocks(t *testing.T) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "locks")
	before := machineLocks
	machineLocks = func() string { return folder }
	t.Cleanup(func() { machineLocks = before })
	return folder
}

// Where the system locks no folder, as Windows, and nothing can be locked beside one, as beside C:\sdks for a user who
// may make no file in C:\, a file of the computer stands for the folder: users and settings folders take turns all the
// same, by every path to it.
func TestAFileOfTheComputerStandsForAFolderThatIsNotLocked(t *testing.T) {
	withoutFolderLocks(t)
	files := useMachineLocks(t)
	directory := filepath.Join(t.TempDir(), "sdks")
	// What stands in the place of the file beside the folder keeps anyone from locking one there.
	for _, made := range []string{directory, directory + DataLockName} {
		if err := os.Mkdir(made, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	lock := NewDataDirectoryLock(directory, false)
	if err := lock.Lock(); err != nil {
		t.Fatalf("nothing locks the folder: %v", err)
	}
	if !isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedHeld) {
		t.Error("a second lock of the folder was taken while the first is held")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(directory, link); err == nil && !isHeldAgainst(t, NewDataDirectoryLock(link, false), expectedHeld) {
		t.Error("a link to the folder is locked apart from it")
	}
	if found := entries(t, files); len(found) != 1 {
		t.Errorf("the files of the computer are %q, want one", found)
	}
	if found := entries(t, directory); len(found) != 0 {
		t.Errorf("the lock wrote into the folder: %q", found)
	}
	lock.Unlock()
	if isHeldAgainst(t, NewDataDirectoryLock(directory, false), expectedFree) {
		t.Error("the folder is still locked after Unlock")
	}
}

// Two folders that the system does not tell apart, as of a volume and a copy of it with its serial number, share the
// file of the computer, which a task takes once: a second lock on it would wait for the first.
func TestFoldersThatTheComputerDoesNotTellApartAreLockedOnce(t *testing.T) {
	withoutFolderLocks(t)
	useMachineLocks(t)
	before := identify
	identify = func(string) (uint64, uint64, error) { return 7, 1, nil }
	t.Cleanup(func() { identify = before })
	parent := t.TempDir()
	var locks []*ProcessLock
	for _, name := range []string{"a", "b"} {
		directory := filepath.Join(parent, name)
		if err := os.Mkdir(directory, 0o750); err != nil {
			t.Fatal(err)
		}
		locks = append(locks, NewDataDirectoryLock(directory, false))
	}
	ctx, cancel := context.WithTimeout(context.Background(), expectedFree)
	defer cancel()
	err := LockDataDirectories(ctx, locks, func(directory string, err error) {
		t.Errorf("%s was not locked: %v", directory, err)
	})
	if err != nil {
		t.Fatalf("a task waits for itself: %v", err)
	}
	for _, lock := range locks {
		lock.Unlock()
	}
}

// Where the system cannot say where a folder leads, as for one on a volume of Windows without a drive letter, the file
// beside it is named after its path as it is written, and another machine sees it there.
func TestAFolderThatCannotBeResolvedIsLockedBesideItsPath(t *testing.T) {
	useMachineLocks(t)
	before := resolveDirectory
	resolveDirectory = func(string) (string, error) { return "", errors.New("incorrect function") }
	t.Cleanup(func() { resolveDirectory = before })
	directory := filepath.Join(t.TempDir(), "sdks")
	if err := os.Mkdir(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	lock := NewDataDirectoryLock(directory, false)
	if err := lock.Lock(); err != nil {
		t.Fatal(err)
	}
	defer lock.Unlock()
	if !isHeldAgainst(t, NewSharedLock(directory+DataLockName), expectedHeld) {
		t.Error("the file beside the folder is not locked")
	}
}

// The order of the data directories is that of what they are: it is the same
// whatever path leads to them, and what is not there comes last.
func TestCompareDirectoriesOrdersFoldersByWhatTheyAre(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, directory := range []string{a, b} {
		if err := os.Mkdir(directory, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	order := CompareDirectories(a, b)
	if order == 0 || CompareDirectories(b, a) != -order {
		t.Errorf("a and b compare as %d and %d", order, CompareDirectories(b, a))
	}
	// A name that sorts the other way leads to the same folder.
	link := filepath.Join(root, "z")
	if order > 0 {
		link = filepath.Join(root, "0")
	}
	if err := os.Symlink(a, link); err == nil {
		if CompareDirectories(link, a) != 0 || CompareDirectories(link, b) != order {
			t.Errorf("a link to a compares as %d with a and %d with b, which a compares %d with",
				CompareDirectories(link, a), CompareDirectories(link, b), order)
		}
	}
	missing := filepath.Join(root, "missing")
	if CompareDirectories(missing, a) != 1 || CompareDirectories(a, missing) != -1 || CompareDirectories(missing, missing) != 0 {
		t.Error("a folder that is not there does not come last")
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
