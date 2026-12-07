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

package gateway

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// What the gateway remembers is replaced whole, into a private file of a private directory, and through the link that
// the file may be, such as one into another volume of a container: the link stays.
func TestTheStateIsWrittenThroughItsLinkIntoAPrivateFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "config", "vfox-plus-gateway")
	kept := filepath.Join(root, "volume", stateFileName)
	if err := os.MkdirAll(filepath.Dir(kept), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := saveState(dir, saved{ID: "0123456789abcdef", Upstream: "https://192.168.1.20:8369"}); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		for _, path := range []string{dir, filepath.Join(dir, stateFileName)} {
			if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s is %v %v, want its owner's only", path, info.Mode(), err)
			}
		}
	}
	if err := os.Remove(filepath.Join(dir, stateFileName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(kept, filepath.Join(dir, stateFileName)); err != nil {
		t.Skipf("no links: %v", err)
	}
	if err := saveState(dir, saved{ID: "0123456789abcdef", Upstream: "https://192.168.1.21:8369"}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(dir, stateFileName)); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("the file is no link any more: %v %v", info, err)
	}
	if got := loadState(filepath.Dir(kept)); got.Upstream != "https://192.168.1.21:8369" {
		t.Errorf("the file that the link leads to holds %#v", got)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("the directory holds %v %v, want the file alone", entries, err)
	}
}
