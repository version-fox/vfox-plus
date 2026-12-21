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

package builddeb

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/goreleaser/fileglob"
)

// nfpm reads the source of a file as a glob: a path with brackets, braces or stars in it names the file it
// names, and only that one.
func TestGlobEscapeNamesTheFileItNames(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "build [old] {x} *y")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "vfox-plus")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	matches, err := fileglob.Glob(globEscape(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0] != file {
		t.Fatalf("the glob of %q matches %q, want only that file", file, matches)
	}
}
