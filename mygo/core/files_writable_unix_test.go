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

package core_test

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// A folder whose project file the application may write is writable, one whose file it may not is not, and the project
// file of either name counts.
func TestAFolderIsWritableWhereItsProjectFileIs(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may write any file that is not on a volume that is read-only")
	}
	var files core.LocalFiles
	for _, name := range []string{".vfox.toml", "vfox.toml"} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			if !files.Writable(folder) {
				t.Fatal("a folder without a project file is writable")
			}
			file := filepath.Join(folder, name)
			if err := os.WriteFile(file, []byte("[tools]\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if !files.Writable(folder) {
				t.Error("a project file that the owner may write is writable")
			}
			if err := os.Chmod(file, 0o400); err != nil {
				t.Fatal(err)
			}
			if files.Writable(folder) {
				t.Error("a project file without a write bit is not writable")
			}
		})
	}
}

// The owner bit of a project file says nothing of who runs the application: a file of another user that is 0644 has it and
// is no file that the application may write, such as /etc/hostname, which a project may link its file to. It was judged
// writable, and `vfox use --project` failed later.
func TestAProjectFileOfAnotherUserIsNotWritableThoughItHasTheOwnerBit(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may write any file that is not on a volume that is read-only")
	}
	var foreign string
	for _, candidate := range []string{"/etc/hostname", "/etc/passwd", "/etc/hosts", "/etc/os-release", "/etc/shells"} {
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o200 != 0 && unix.Access(candidate, unix.W_OK) != nil {
			foreign = candidate
			break
		}
	}
	if foreign == "" {
		t.Skip("no file of the system has the owner bit and cannot be written by this user")
	}
	folder := t.TempDir()
	if err := os.Symlink(foreign, filepath.Join(folder, ".vfox.toml")); err != nil {
		t.Skipf("no links: %v", err)
	}
	var files core.LocalFiles
	if files.Writable(folder) {
		t.Errorf("the project file of %s, which this user cannot write, is writable", foreign)
	}
}
