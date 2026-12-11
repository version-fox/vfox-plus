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

//go:build windows

package settings_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
)

func TestSettingsPathWindows(t *testing.T) {
	got, err := settings.SettingsPath(map[string]string{"APPDATA": `C:\Users\me\AppData\Roaming`}, `C:\fallback`)
	want := filepath.Join(`C:\Users\me\AppData\Roaming`, "vfox-plus", "settings.json")
	if err != nil || got != want {
		t.Errorf("got %q %v, want %q", got, err, want)
	}
}

// Where nothing tells a folder, the path is no relative one, which would lead to the current directory.
func TestSettingsPathWindowsIsNeverRelative(t *testing.T) {
	// The variable of the process is the last that the path is asked.
	t.Setenv("APPDATA", "")
	got, err := settings.SettingsPath(map[string]string{}, "")
	if got != "" || !errors.Is(err, settings.ErrNoConfigDirectory) {
		t.Errorf("got %q %v", got, err)
	}
}
