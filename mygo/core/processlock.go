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
	"os"
	"path/filepath"
)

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
type ProcessLock struct {
	path string
	file *os.File
}

// NewProcessLock creates a lock on path. The file, and the folders of it that are
// missing, are made on first use.
func NewProcessLock(path string) *ProcessLock {
	return &ProcessLock{path: path}
}

// open opens the file of the lock, which it makes with its folder where they are
// missing: the lock lies in the folder of the settings, which nothing else makes
// before the settings are saved for the first time.
func (l *ProcessLock) open() (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o750); err != nil {
		return nil, err
	}
	return os.OpenFile(l.path, os.O_CREATE|os.O_RDWR, 0o600)
}

// Unlock releases the lock. Unlocking an unlocked lock does nothing.
func (l *ProcessLock) Unlock() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}
