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
	"syscall"
)

// errorSharingViolation is ERROR_SHARING_VIOLATION, which the syscall package
// does not name.
const errorSharingViolation syscall.Errno = 32

// replace renames the file at name over target. os.Rename replaces a file on
// Windows as well (MoveFileEx with MOVEFILE_REPLACE_EXISTING), but not one that is
// read-only, which a rename of Unix replaces: such a target loses the attribute
// and is replaced, and gets it back where the rename fails all the same. The new
// file has its own mode.
func replace(name, target string) error {
	err := os.Rename(name, target)
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		return err
	}
	info, statErr := os.Lstat(target)
	if statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o200 != 0 {
		return err
	}
	if os.Chmod(target, info.Mode().Perm()|0o200) != nil {
		return err
	}
	if err = os.Rename(name, target); err != nil {
		_ = os.Chmod(target, info.Mode().Perm())
	}
	return err
}

// held reports whether err is what Windows says of a file that another program
// holds open. A rename over a file needs the right to delete it, which the os
// package, and most programs, do not share when they open a file: until such a
// program closes it, the rename fails with ERROR_ACCESS_DENIED or
// ERROR_SHARING_VIOLATION.
func held(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == syscall.ERROR_ACCESS_DENIED || errno == errorSharingViolation)
}
