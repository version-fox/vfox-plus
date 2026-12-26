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

//go:build unix

package core

import (
	"os"

	"golang.org/x/sys/unix"
)

// directoryWritable asks the system whether this process may write into the directory.
func directoryWritable(path string, _ os.FileInfo) bool {
	return unix.Access(path, unix.W_OK|unix.X_OK) == nil
}

// fileWritable asks the system whether this process may write the file, which the mode of the file does not say: its owner
// bit is set for a file of another user that is 0644, which is none that this process may write, and a file on a volume
// that is mounted read-only has it as well.
func fileWritable(path string, _ os.FileInfo) bool {
	return unix.Access(path, unix.W_OK) == nil
}
