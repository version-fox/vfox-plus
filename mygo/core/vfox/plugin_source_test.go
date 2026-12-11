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

package vfox_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// prepare prepares source for a vfox on this machine.
func prepare(t *testing.T, source, temporaryRoot string) vfox.PreparedPluginSource {
	t.Helper()
	prepared, err := vfox.PreparePluginSource(core.LocalFiles{}, source, temporaryRoot, false)
	if err != nil {
		t.Fatal(err)
	}
	return prepared
}

func TestTemporaryDirectory(t *testing.T) {
	home := t.TempDir()
	temporary := func(environment map[string]string) string {
		return vfox.VfoxTemporaryDirectory(core.LocalFiles{}, runtime.GOOS, environment)
	}
	environment := map[string]string{"HOME": home, "USERPROFILE": home}
	if got := temporary(environment); got != filepath.Join(home, ".vfox", "tmp") {
		t.Errorf("got %q", got)
	}
	if err := os.MkdirAll(filepath.Join(home, ".version-fox"), 0o750); err != nil {
		t.Fatal(err)
	}
	if got := temporary(environment); got != filepath.Join(home, ".version-fox", "tmp") {
		t.Errorf("got %q", got)
	}
	if got := temporary(map[string]string{}); got == "" || !filepath.IsAbs(got) {
		t.Errorf("got %q", got)
	}
}

// vfox of this machine reads the file where it is, which it leaves there since 1.1.1; a URL is its to fetch.
func TestSourcesOfThisMachineArePassedThrough(t *testing.T) {
	root := t.TempDir()
	for _, source := range []string{"https://example.com/p.lua", "http://127.0.0.1:8080/p.zip", filepath.Join(root, "p.zip"), filepath.Join(root, "mine.lua")} {
		prepared := prepare(t, source, filepath.Join(root, "tmp"))
		if prepared.Path != source || prepared.IsCopy() {
			t.Errorf("got %#v", prepared)
		}
		prepared.Dispose()
	}
	if vfox.IsRemotePluginSource(filepath.Join(root, "mine.lua")) || !vfox.IsRemotePluginSource("http://127.0.0.1:8080/p.zip") {
		t.Error("what is a URL")
	}
}

// A vfox on another machine gets a copy of every file of this one, and none of a
// file that this machine cannot read: the path could name another file there.
func TestEveryFileIsCopiedElsewhere(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "p.zip")
	if err := os.WriteFile(archive, []byte("PK"), 0o600); err != nil {
		t.Fatal(err)
	}
	temporary := filepath.Join(root, "tmp")
	prepared, err := vfox.PreparePluginSource(core.LocalFiles{}, archive, temporary, true)
	if err != nil || !prepared.IsCopy() || prepared.Path == archive || filepath.Base(prepared.Path) != "p.zip" {
		t.Fatalf("got %#v %v", prepared, err)
	}
	prepared.Dispose()
	if prepared, err := vfox.PreparePluginSource(core.LocalFiles{}, "https://example.com/p.lua", temporary, true); err != nil || prepared.IsCopy() {
		t.Errorf("a URL: %#v %v", prepared, err)
	}
	if _, err := vfox.PreparePluginSource(core.LocalFiles{}, filepath.Join(root, "missing.lua"), temporary, true); err == nil {
		t.Error("a file that cannot be read has to fail")
	}
}
