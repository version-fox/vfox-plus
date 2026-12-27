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
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// flockDescriptor is flock(2), which a test replaces to play a file system that
// does not lock folders.
var flockDescriptor = syscall.Flock

// lockFolder takes flock(2) on the data directory l.path itself, which it opens
// to read, as long as ctx lets it wait, and reports whether it holds it.
func (l *ProcessLock) lockFolder(ctx context.Context) (bool, error) {
	folder, err := os.OpenFile(l.path, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return false, err
	}
	for {
		err := flockDescriptor(int(folder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) //nolint:gosec // A descriptor is an int.
		switch {
		case err == nil:
			l.held = append(l.held, func() {
				_ = syscall.Flock(int(folder.Fd()), syscall.LOCK_UN) //nolint:gosec // A descriptor is an int.
				_ = folder.Close()
			})
			return true, nil
		case !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR):
			_ = folder.Close()
			return false, &fs.PathError{Op: "flock", Path: l.path, Err: err}
		}
		select {
		case <-ctx.Done():
			_ = folder.Close()
			return false, ctx.Err()
		case <-time.After(lockRetryDelay):
		}
	}
}

// machineLockFolder is empty: the folders themselves are locked (flock), so that
// no file of the computer stands for one.
func machineLockFolder() string { return "" }

// finalPath is the path of directory with every link resolved.
func finalPath(directory string) (string, error) { return filepath.EvalSymlinks(directory) }

// directoryIdentity are the inode and the device of the directory at path.
func directoryIdentity(path string) (index, volume uint64, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, fmt.Errorf("no inode of %s", path)
	}
	return uint64(stat.Ino), uint64(stat.Dev), nil //nolint:unconvert,gosec // Dev is an int32 on some Unix systems.
}
