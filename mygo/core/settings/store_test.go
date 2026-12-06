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

package settings_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
)

func TestSettingsPathFollowsTheXDGDirectories(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix paths; see store_windows_test.go")
	}
	for name, tc := range map[string]struct {
		environment map[string]string
		want        string
	}{
		"xdg":      {map[string]string{"XDG_CONFIG_HOME": "/cfg", "HOME": "/h"}, "/cfg/vfox-plus/settings.json"},
		"relative": {map[string]string{"XDG_CONFIG_HOME": "cfg", "HOME": "/h"}, "/h/.config/vfox-plus/settings.json"},
		"home":     {map[string]string{"HOME": "/home/u"}, "/home/u/.config/vfox-plus/settings.json"},
		"fallback": {map[string]string{}, "/fallback/.config/vfox-plus/settings.json"},
	} {
		if got := settings.SettingsPath(tc.environment, "/fallback"); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestFileStoreSavesAtomicallyAndLoadsWhatItSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "vfox-plus", "settings.json")
	store := settings.JSONFileSettingsStore{Path: path}
	if loaded := store.Load(); loaded.Theme != settings.ThemeSystem {
		t.Fatalf("a missing file gives the defaults, got %#v", loaded)
	}
	changed := settings.DefaultSettings()
	changed.Theme = settings.ThemeDark
	changed.RailExpanded = true
	changed.ExtraEnvironment = map[string]string{"A": "1"}
	changed.Unknown = map[string]interface{}{"future": true}
	if err := store.Save(changed); err != nil {
		t.Fatal(err)
	}
	loaded := store.Load()
	if loaded.Theme != settings.ThemeDark || !loaded.RailExpanded || loaded.ExtraEnvironment["A"] != "1" || loaded.Unknown["future"] != true {
		t.Errorf("got %#v", loaded)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Errorf("no temporary file is left behind: %v %v", entries, err)
	}
}

// What a settings file holds that is worth keeping.
const richSettings = `{"theme":"dark","extraEnvironment":{"VFOX_NODEJS_MIRROR":"https://mirror.example/node"},` +
	`"projects":["/work/app"],"sshHosts":[{"id":"ssh:dev","name":"dev","destination":"me@dev.example"}],"railExpanded":false}`

// Some editors of Windows write a byte order mark before the JSON.
func TestFileStoreReadsAFileThatStartsWithAByteOrderMark(t *testing.T) {
	utf16Text := func(order binary.AppendByteOrder, mark []byte) []byte {
		units := utf16.Encode([]rune(richSettings))
		content := mark
		for _, unit := range units {
			content = order.AppendUint16(content, unit)
		}
		return content
	}
	for name, content := range map[string][]byte{
		"UTF-8":    append([]byte{0xEF, 0xBB, 0xBF}, richSettings...),
		"UTF-16LE": utf16Text(binary.LittleEndian, []byte{0xFF, 0xFE}),
		"UTF-16BE": utf16Text(binary.BigEndian, []byte{0xFE, 0xFF}),
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		loaded := settings.JSONFileSettingsStore{Path: path}.Load()
		if loaded.Theme != settings.ThemeDark || loaded.ExtraEnvironment["VFOX_NODEJS_MIRROR"] != "https://mirror.example/node" ||
			len(loaded.Projects) != 1 || len(loaded.SSHHosts) != 1 || loaded.SSHHosts[0].Destination != "me@dev.example" {
			t.Errorf("%s: got %#v", name, loaded)
		}
		// Nothing was moved, and the file is as it was.
		entries, err := os.ReadDir(filepath.Dir(path))
		if err != nil || len(entries) != 1 {
			t.Errorf("%s: %v %v", name, entries, err)
		}
	}
}

// A file that cannot be used is kept, renamed, so that what the next save writes
// does not replace it, and the settings are the defaults.
func TestFileStoreKeepsAFileThatItCannotUse(t *testing.T) {
	for name, content := range map[string]string{
		"not JSON":          "{not json" + richSettings,
		"a comment":         "// my settings\n" + richSettings,
		"a trailing comma":  strings.Replace(richSettings, `"railExpanded":false`, `"railExpanded":false,`, 1),
		"a list":            `[` + richSettings + `]`,
		"a string":          `"settings"`,
		"null":              `null`,
		"half of the file":  richSettings[:len(richSettings)/2],
		"a wrong encoding":  "\xff\xfe{\x00",
		"JSON that is cut":  "\xef\xbb\xbf" + richSettings[:40],
		"binary":            "\x00\x01\x02",
		"another byte mark": "\xfe\xff{",
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		store := settings.JSONFileSettingsStore{Path: path}
		if loaded := store.Load(); !loaded.Equal(settings.DefaultSettings()) {
			t.Errorf("%s: got %#v", name, loaded)
		}
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s: the file is still where the next save writes", name)
		}
		kept, err := filepath.Glob(path + ".invalid-*")
		if err != nil || len(kept) != 1 {
			t.Fatalf("%s: kept %v %v", name, kept, err)
		}
		if got, err := os.ReadFile(kept[0]); err != nil || string(got) != content { //nolint:gosec // A file of the test.
			t.Errorf("%s: the kept file holds %q %v", name, got, err)
		}
		// The change that is saved next leaves it alone.
		changed := settings.DefaultSettings()
		changed.RailExpanded = true
		if err := store.Save(changed); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(kept[0]); err != nil || string(got) != content { //nolint:gosec // A file of the test.
			t.Errorf("%s: the kept file was changed: %q %v", name, got, err)
		}
		if !store.Load().RailExpanded {
			t.Errorf("%s: the change was not saved", name)
		}
	}
}

// A file with nothing in it holds nothing to keep.
func TestFileStoreTakesAnEmptyFileForNoSettings(t *testing.T) {
	for _, content := range []string{"", " \n\t", "\xef\xbb\xbf", "\xef\xbb\xbf\n"} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if loaded := (settings.JSONFileSettingsStore{Path: path}.Load()); !loaded.Equal(settings.DefaultSettings()) {
			t.Errorf("%q: got %#v", content, loaded)
		}
		if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
			t.Errorf("%q: %v", content, entries)
		}
	}
}

// A file that cannot be read, such as a folder, is kept too.
func TestFileStoreKeepsWhatItCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if loaded := (settings.JSONFileSettingsStore{Path: path}.Load()); !loaded.Equal(settings.DefaultSettings()) {
		t.Errorf("got %#v", loaded)
	}
	if kept, _ := filepath.Glob(path + ".invalid-*"); len(kept) != 1 {
		t.Errorf("kept %v", kept)
	}
}

func TestFileStoreFailsWhereItCannotWrite(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory cannot be made inside a file.
	store := settings.JSONFileSettingsStore{Path: filepath.Join(blocker, "settings.json")}
	if err := store.Save(settings.DefaultSettings()); err == nil {
		t.Error("expected an error")
	}
}

func TestMemoryStoreKeepsACopy(t *testing.T) {
	initial := settings.DefaultSettings()
	store := settings.NewMemorySettingsStore(initial)
	initial.ExtraEnvironment["A"] = "1"
	if len(store.Load().ExtraEnvironment) != 0 {
		t.Error("the store holds a copy")
	}
}
