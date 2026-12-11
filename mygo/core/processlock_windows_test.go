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
	"testing"
)

// withoutFolderLocks does nothing: Windows locks no folder.
func withoutFolderLocks(*testing.T) {}

// The root of a drive has no folder beside it, and Windows locks no folder: the file of the computer, in %ProgramData%,
// is what locks it. Nothing is written into the drive, as the folder holds installations alone.
func TestTheRootOfADriveIsLocked(t *testing.T) {
	programData := t.TempDir()
	t.Setenv("ProgramData", programData)
	root := filepath.VolumeName(programData) + `\`
	lock := NewDataDirectoryLock(root, false)
	if err := lock.Lock(); err != nil {
		t.Fatalf("nothing locks %s: %v", root, err)
	}
	defer lock.Unlock()
	if !isHeldAgainst(t, NewDataDirectoryLock(root, false), expectedHeld) {
		t.Error("a second lock of the root was taken while the first is held")
	}
	files := filepath.Join(programData, "vfox-plus", "locks")
	if found := entries(t, files); len(found) != 1 {
		t.Errorf("the files of the computer are %q, want one", found)
	}
	if _, err := os.Stat(filepath.Join(root, DataLockName)); err == nil {
		t.Error("a file was made in the root of the drive")
	}
}
