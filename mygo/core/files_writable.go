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

// Writable reports whether the application may change the files of the directory
// at path: it may make the project file in it, and change the one that is there.
// It makes and removes nothing. Where the system can be asked (Unix) it is asked,
// of the folder and of each project file in it: the owner bit of a file says
// nothing of who runs the application, and a file of another user that is 0644
// has it and cannot be written. Windows has no better answer than the read-only
// attribute of the file itself, and none from the folder: Explorer sets it on a
// folder that has a custom view, which can be written all the same.
func (LocalFiles) Writable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	if !directoryWritable(path, info) {
		return false
	}
	for _, name := range []string{".vfox.toml", "vfox.toml"} {
		file := filepath.Join(path, name)
		if found, err := os.Stat(file); err == nil && !fileWritable(file, found) {
			return false
		}
	}
	return true
}
