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

//go:build linux

package screenshots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A session that has not the settings of the pictures, such as that of the user who runs the command on a desktop, is not one
// that the pictures are taken in: a window of it would be maximized, with a banner over it.
func TestAShellThatIsNotTheSessionOfThePicturesIsRefused(t *testing.T) {
	sh, err := openShell()
	if err == nil {
		_ = sh.close()
		t.Skip("this is a session that has the settings of the pictures, and a shell that runs in unsafe mode")
	}
	if sh != nil || !strings.Contains(err.Error(), "vfxtool sandbox screenshots") {
		t.Errorf("openShell = %v, %v; want it to refuse and say how to take the pictures", sh, err)
	}
}

func TestTheSettingsOfTheSessionAreLinkedIntoTheHomeOfTheApplication(t *testing.T) {
	session := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", session)
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(filepath.Join(home, ".config", "vfox-plus"), 0o755); err != nil {
		t.Fatal(err)
	}
	sh := &shell{}
	if err := sh.link(home); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(filepath.Join(home, ".config", "dconf")); err != nil || got != filepath.Join(session, "dconf") {
		t.Errorf("the link of the settings is %q, %v; want the database of the session at %s", got, err, filepath.Join(session, "dconf"))
	}
	// A home directory that has settings of its own is not written over.
	if err := sh.link(home); err == nil {
		t.Error("the settings of the session were linked over those of the home directory")
	}
	// Nor is the one that is not there yet a reason to fail: the directory of the settings is made.
	if err := sh.link(filepath.Join(t.TempDir(), "new")); err != nil {
		t.Errorf("a home directory without .config: %v", err)
	}
}
