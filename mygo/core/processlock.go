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
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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

// What the system says of a data directory and of the computer, which a test
// replaces: where the path of a directory leads, what the directory is, and the
// folder of the files that stand for folders (see lockOnMachine).
var (
	resolveDirectory = finalPath
	identify         = directoryIdentity
	machineLocks     = machineLockFolder
)

// DataLockName is the file of the lock that the tasks hold inside the folders of
// vfox, the one in the home folder and VFOX_HOME, and the end of the name of the
// file beside a data directory that locks it where the directory itself cannot be
// locked (see NewDataDirectoryLock). The tasks that run in another environment
// take the same locks there, with flock(1) (see package env).
const DataLockName = ".vfox-plus.lock"

// ProcessLock serializes state-changing vfox commands across processes.
//
// The task queue runs one command at a time, but only within its own process.
// The applications of two users, a second one of the same user with other
// settings, the end-to-end tests, or an environment that is this machine seen
// another way, such as an SSH host that is localhost, can change one vfox data
// directory at the same time, and vfox itself does not lock it. A task of the
// computer therefore holds the lock of each data directory of vfox that its
// command may change (see NewDataDirectoryLock), and then the lock of the
// computer next to the settings (`tasks.lock`, which is all that a vfox-plus from
// before the locks of the data directories takes), while its process runs, so
// that concurrent installs, uses and removals cannot corrupt `.vfox.toml` or the
// symlinks. A task of another environment holds the lock of the environment next
// to the settings, and then the locks of the data directories there, which the
// wrapper that runs vfox takes with flock(1) (see package env). Every task takes
// the locks of the data directories in one order, that of what the directories
// are and not of what vfox keeps in them (see LockDataDirectories), so that two
// tasks do not wait for each other, whatever their configurations. The lock is
// advisory and released when the holder dies, so a crashed process never wedges
// the others; pass an empty path to disable it.
//
// A lock is held by the value that took it, and a second value on the same path
// waits for the first even in the same process: it is a lock of flock(2) on Linux
// and macOS and of LockFileEx on Windows, which this takes on a file through
// github.com/gofrs/flock. A value is for one goroutine at a time.
type ProcessLock struct {
	path string
	// folder is, for a lock on a file in a folder that other users may use too
	// (see NewSharedLock), the folder whose mode the file takes.
	folder string
	// directory reports the lock of the data directory path (see
	// NewDataDirectoryLock), and inside that it takes the file inside as well.
	directory, inside bool
	// held releases what the lock holds, in the order in which it was taken.
	held []func()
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
	return &ProcessLock{path: path, folder: filepath.Dir(path)}
}

// NewDataDirectoryLock creates the lock of the data directory of vfox at
// directory, which every task whose command may change the directory takes,
// whatever vfox keeps in it for that task. On Linux and macOS it locks the
// directory itself (flock). Windows locks no folder: there a file of the computer
// stands for the directory, one that its users share, named after what the
// directory is (see lockOnMachine), so that they take turns whatever each of them
// may write in or beside it.
//
// A lock on a folder holds on one machine only, also where the folder is on a
// network file system that other machines share, whose server holds the locks on
// files for all of them. So the lock takes a file as well:
//
//   - with inside, for the folders of vfox, which are no folders of
//     installations, the file DataLockName inside;
//   - without it, for the folder of the installations, the file beside it,
//     `<directory>.vfox-plus.lock`, where that is there or can be made: nothing is
//     written into the directory, since `vfox migrate` refuses to move a folder of
//     installations that holds anything that vfox did not put there. Two machines
//     exclude each other by it where they share the folder that holds it too.
//
// The file beside the directory is also what locks a directory that cannot be
// locked itself, as one that the user may not read or on a file system that does
// not lock folders. On Windows every directory has it, besides the file of the
// computer, for the machines that share the directory.
//
// The lock is taken where any of these is: LockContext fails only where none can
// be. LockDataDirectories takes those of several directories.
func NewDataDirectoryLock(directory string, inside bool) *ProcessLock {
	return &ProcessLock{path: directory, directory: true, inside: inside}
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
	switch {
	case l.directory:
		var why error
		if err := LockDataDirectories(ctx, []*ProcessLock{l}, func(_ string, err error) { why = err }); err != nil {
			return err
		}
		return why
	case l.folder != "":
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
	folder, err := os.Stat(l.folder)
	if err != nil {
		return err
	}
	if err := makeShared(l.path, SharedLockMode(folder.Mode())); err != nil {
		return err
	}
	err = l.take(ctx, flock.New(l.path, flock.SetFlag(os.O_RDWR)))
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		// A file of another user that this one may only read, or a file system
		// that is mounted read-only.
		err = l.take(ctx, flock.New(l.path, flock.SetFlag(os.O_RDONLY)))
	}
	return err
}

// LockDataDirectories takes locks, which NewDataDirectoryLock made, in the order
// in which every task takes them, waiting while other processes hold them, until
// ctx ends: then it gives up with the error of ctx, holding none of them. A
// directory that cannot be locked at all is given to unlocked, with why.
//
// The order is that of what the directories are (see CompareDirectories), not of
// what vfox keeps in them: for each directory, what locks the folder itself and
// the file inside it; and then, in the same order, the files beside the
// directories. Those come after everything else, so that a task that holds one
// waits for no folder: two tasks do not wait for each other, whatever their
// configurations, also where they are of two machines that see the files and not
// each other's locks on folders, and number the file systems differently.
func LockDataDirectories(ctx context.Context, locks []*ProcessLock, unlocked func(directory string, err error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// A data directory that is not there has nothing to protect: nothing is made
	// in it, or beside it.
	var ordered []*ProcessLock
	for _, l := range locks {
		info, err := os.Stat(l.path)
		if err == nil && !info.IsDir() {
			err = &fs.PathError{Op: "lock", Path: l.path, Err: syscall.ENOTDIR}
		}
		if err != nil {
			unlocked(l.path, err)
			continue
		}
		ordered = append(ordered, l)
	}
	slices.SortStableFunc(ordered, func(a, b *ProcessLock) int { return CompareDirectories(a.path, b.path) })
	giveUp := func() error {
		for _, l := range ordered {
			l.Unlock()
		}
		return ctx.Err()
	}
	// Why each folder itself is not locked, where it is not, and whether it is.
	folderErrs, folderLocked := make([]error, len(ordered)), make([]bool, len(ordered))
	// The files of the computer that this call holds (see lockOnMachine).
	taken := map[string]bool{}
	for i, l := range ordered {
		folderLocked[i], folderErrs[i] = l.lockWithin(ctx, taken)
		if ctx.Err() != nil {
			return giveUp()
		}
	}
	for i, l := range ordered {
		why := folderErrs[i]
		// A folder of vfox that is locked itself has its file inside.
		if !folderLocked[i] || !l.inside {
			besideErr := l.lockBeside(ctx)
			if ctx.Err() != nil {
				return giveUp()
			}
			switch {
			case why == nil:
				why = besideErr
			case besideErr != nil:
				why = fmt.Errorf("%w, and %w", why, besideErr)
			}
		}
		if len(l.held) == 0 {
			unlocked(l.path, why)
		}
	}
	return nil
}

// lockWithin takes the part of the lock of a data directory that comes first: the
// folder itself, or, where that cannot be locked, the file of the computer that
// stands for it where the system has one, and the file inside a folder of vfox.
// It reports whether the folder itself is locked, which a file of the computer is
// not for another machine that shares the folder, and why not where that failed.
func (l *ProcessLock) lockWithin(ctx context.Context, taken map[string]bool) (bool, error) {
	locked, err := l.lockFolder(ctx)
	if !locked && ctx.Err() == nil {
		err = errors.Join(err, l.lockOnMachine(ctx, taken))
	}
	if l.inside && ctx.Err() == nil {
		file := NewSharedLock(filepath.Join(l.path, DataLockName))
		if file.LockContext(ctx) == nil {
			l.held = append(l.held, file.Unlock)
		}
	}
	return locked, err
}

// lockOnMachine locks, where the system has one, the file of the computer that
// stands for the folder l.path (see machineLockFolder): every user of the computer
// comes to it, whatever they may write in or beside the folder, by every path that
// leads there. It is named after what the folder is, the serial number of its
// volume and the index of its file.
//
// Folders that the system does not tell apart share the file, such as those of a
// copy of a volume with its serial number, or of a file system without indexes:
// their tasks take turns more than they need to, and no two wait for each other,
// since the file stands where those folders do in the order of the folders. taken
// holds the files that this call holds already: a second lock on one of them would
// wait for the first.
func (l *ProcessLock) lockOnMachine(ctx context.Context, taken map[string]bool) error {
	folder := machineLocks()
	if folder == "" {
		return nil
	}
	index, volume, err := identify(l.path)
	if err != nil {
		return err
	}
	path := filepath.Join(folder, fmt.Sprintf("%08x-%016x.lock", volume, index))
	if taken[path] {
		l.held = append(l.held, func() {})
		return nil
	}
	if err := os.MkdirAll(folder, 0o755); err != nil { //nolint:gosec // G301: the users of the computer share it.
		return err
	}
	file := NewSharedLock(path)
	if err := file.LockContext(ctx); err != nil {
		return err
	}
	l.held = append(l.held, file.Unlock)
	taken[path] = true
	return nil
}

// lockBeside takes the lock of the file beside the data directory,
// `<directory>.vfox-plus.lock`, named after the directory as the system resolves
// it, so that every path to it names one file.
func (l *ProcessLock) lockBeside(ctx context.Context) error {
	real, err := resolveDirectory(l.path)
	if err != nil {
		// What the system cannot say, as of a folder on a volume of Windows without a
		// drive letter or on the RAM disk of a driver that does not tell it: the
		// directory is named as its path is written.
		real = filepath.Clean(l.path)
	}
	if filepath.Dir(real) == real {
		return fmt.Errorf("%s has no folder beside it", real)
	}
	// The file is as writable as the directory that it stands for.
	file := &ProcessLock{path: real + DataLockName, folder: l.path}
	if err := file.LockContext(ctx); err != nil {
		return err
	}
	l.held = append(l.held, file.Unlock)
	return nil
}

// take waits for lock until ctx ends, asking every lockRetryDelay, and keeps it
// once it has it.
func (l *ProcessLock) take(ctx context.Context, lock *flock.Flock) error {
	// It returns without an error only when it has the lock.
	if _, err := lock.TryLockContext(ctx, lockRetryDelay); err != nil {
		return err
	}
	l.held = append(l.held, func() { _ = lock.Unlock() })
	return nil
}

// makeShared makes the file of a shared lock with mode where it is missing.
func makeShared(path string, mode fs.FileMode) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode) //nolint:gosec // The lock of a data directory of vfox.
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
	for i := len(l.held) - 1; i >= 0; i-- {
		l.held[i]()
	}
	l.held = nil
}

// CompareDirectories orders the data directories of vfox as every task locks
// them: by what each folder is, its inode and then its device (the index and the
// volume of its file on Windows), and not by its path, which differs where an
// environment sees the folder by another one, as a container that mounts it does.
// A folder that cannot be told apart this way comes after those that can. It
// returns -1, 0 or 1.
func CompareDirectories(a, b string) int {
	aIndex, aVolume, aErr := directoryIdentity(a)
	bIndex, bVolume, bErr := directoryIdentity(b)
	switch {
	case aErr != nil && bErr != nil:
		return 0
	case aErr != nil:
		return 1
	case bErr != nil:
		return -1
	}
	return cmp.Or(cmp.Compare(aIndex, bIndex), cmp.Compare(aVolume, bVolume))
}
