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
	"encoding/json"
	"errors"
	"io/fs"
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
		if got, err := settings.SettingsPath(tc.environment, "/fallback"); err != nil || got != tc.want {
			t.Errorf("%s: got %q %v, want %q", name, got, err, tc.want)
		}
	}
}

// The settings, the lock of the tasks and the key of the server for other devices are written in one folder.
// Where the environment tells none, which is no folder that is whole, they go nowhere: not to the current
// directory, which is where a relative path leads.
func TestSettingsPathIsNeverRelative(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix paths; see store_windows_test.go")
	}
	for name, tc := range map[string]struct {
		environment map[string]string
		home        string
	}{
		"no environment":                      {map[string]string{}, ""},
		"an empty home":                       {map[string]string{"HOME": ""}, ""},
		"a relative home":                     {map[string]string{"HOME": "home"}, "home"},
		"a relative configuration":            {map[string]string{"XDG_CONFIG_HOME": "config"}, ""},
		"a relative one and a relative home":  {map[string]string{"XDG_CONFIG_HOME": "config", "HOME": "home"}, "home"},
		"only the home that the system tells": {map[string]string{}, "relative"},
	} {
		got, err := settings.SettingsPath(tc.environment, tc.home)
		if got != "" || !errors.Is(err, settings.ErrNoConfigDirectory) {
			t.Errorf("%s: got %q %v", name, got, err)
		}
		// The message says what to set.
		if err != nil && !strings.Contains(err.Error(), "XDG_CONFIG_HOME") {
			t.Errorf("%s: the message does not say which variables: %v", name, err)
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
	if loaded.Theme != settings.ThemeDark || !loaded.RailExpanded || loaded.ExtraEnvironment["A"] != "1" {
		t.Errorf("got %#v", loaded)
	}
	if text, err := json.Marshal(loaded.Unknown["future"]); err != nil || string(text) != "true" {
		t.Errorf("an unknown key is saved as %s, %v", text, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Errorf("no temporary file is left behind: %v %v", entries, err)
	}
}

// isLink reports whether path is a link.
func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

// modeOf is the mode of path, or why it has none, as a test says it.
func modeOf(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return err.Error()
	}
	return info.Mode().String()
}

// A settings file that a dotfile manager keeps elsewhere and links to is written through the link,
// which stays a link, and it keeps the mode that its owner gave it.
func TestFileStoreSavesThroughALinkAndKeepsTheModeOfTheFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the modes of files are Unix's, and a link needs a privilege on Windows")
	}
	for name, link := range map[string]func(t *testing.T, root, dotfile, path string){
		"a relative link": func(t *testing.T, _, _, path string) {
			if err := os.Symlink(filepath.Join("..", "dotfiles", "vfox-plus-settings.json"), path); err != nil {
				t.Fatal(err)
			}
		},
		"an absolute link": func(t *testing.T, _, dotfile, path string) {
			if err := os.Symlink(dotfile, path); err != nil {
				t.Fatal(err)
			}
		},
		"a link to a link": func(t *testing.T, root, dotfile, path string) {
			middle := filepath.Join(root, "middle.json")
			if err := os.Symlink(dotfile, middle); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(middle, path); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dotfile := filepath.Join(root, "dotfiles", "vfox-plus-settings.json")
			path := filepath.Join(root, "config", "settings.json")
			for _, directory := range []string{filepath.Dir(dotfile), filepath.Dir(path)} {
				if err := os.MkdirAll(directory, 0o750); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(dotfile, []byte(richSettings), 0o600); err != nil {
				t.Fatal(err)
			}
			// What a dotfile manager makes of a file: readable by the group and by others.
			if err := os.Chmod(dotfile, 0o664); err != nil { //nolint:gosec // A mode that saving has to keep.
				t.Fatal(err)
			}
			link(t, root, dotfile, path)
			store := settings.JSONFileSettingsStore{Path: path}
			loaded := store.Load()
			loaded.RailExpanded = true
			if err := store.Save(loaded); err != nil {
				t.Fatal(err)
			}
			if !isLink(path) {
				t.Errorf("settings.json is not a link any more: %s", modeOf(path))
			}
			// The file that the link leads to holds the change, and what it held before.
			saved := settings.JSONFileSettingsStore{Path: dotfile}.Load()
			if !saved.RailExpanded || saved.Theme != settings.ThemeDark || len(saved.Projects) != 1 {
				t.Errorf("the file of the dotfiles holds %#v", saved)
			}
			if info, err := os.Stat(dotfile); err != nil || info.Mode().Perm() != 0o664 {
				t.Errorf("the mode of the file is %s, want -rw-rw-r--", modeOf(dotfile))
			}
			// Nothing but the file and the link that were there is left behind, in either folder.
			for _, directory := range []string{filepath.Dir(dotfile), filepath.Dir(path)} {
				if entries, err := os.ReadDir(directory); err != nil || len(entries) != 1 {
					t.Errorf("%s holds %v %v, want one entry", directory, entries, err)
				}
			}
		})
	}
}

// A file that is not a link keeps its mode when it is saved, and a new one is for its owner only.
func TestFileStoreKeepsTheModeOfAFileAndMakesANewOneForItsOwner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the mode of a file is Unix's")
	}
	path := filepath.Join(t.TempDir(), "vfox-plus", "settings.json")
	store := settings.JSONFileSettingsStore{Path: path}
	if err := store.Save(settings.DefaultSettings()); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("a new file is %s, want -rw-------", modeOf(path))
	}
	for _, mode := range []os.FileMode{0o640, 0o644, 0o400} {
		if err := os.Chmod(path, mode); err != nil { //nolint:gosec // A mode that saving has to keep.
			t.Fatal(err)
		}
		changed := store.Load()
		changed.RailExpanded = !changed.RailExpanded
		if err := store.Save(changed); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%v: the file was saved as %s", mode, modeOf(path))
		}
	}
}

// A link that leads nowhere yet, such as one to a file that the dotfiles do not have yet, is written through as
// well: the file that it names is made.
func TestFileStoreMakesTheFileThatALinkNames(t *testing.T) {
	root := t.TempDir()
	dotfile := filepath.Join(root, "dotfiles", "vfox-plus-settings.json")
	path := filepath.Join(root, "config", "settings.json")
	for _, directory := range []string{filepath.Dir(dotfile), filepath.Dir(path)} {
		if err := os.MkdirAll(directory, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(dotfile, path); err != nil {
		t.Skipf("no links: %v", err)
	}
	changed := settings.DefaultSettings()
	changed.RailExpanded = true
	if err := (settings.JSONFileSettingsStore{Path: path}).Save(changed); err != nil {
		t.Fatal(err)
	}
	if !isLink(path) {
		t.Errorf("settings.json is not a link any more: %s", modeOf(path))
	}
	if !(settings.JSONFileSettingsStore{Path: dotfile}.Load().RailExpanded) {
		t.Error("the file that the link names does not hold the change")
	}
}

// A link that leads to itself is no file to write.
func TestFileStoreFailsForALinkThatLeadsToItself(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Symlink(path, path); err != nil {
		t.Skipf("no links: %v", err)
	}
	if err := (settings.JSONFileSettingsStore{Path: path}).Save(settings.DefaultSettings()); err == nil {
		t.Error("expected an error")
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

// A settings file that is a link, such as one to a file that a dotfile manager keeps,
// and that cannot be used, such as with the marks of a conflict: the file that the link
// leads to is set aside, the link stays, and the next save writes the file through it,
// so that it is the file of the dotfiles that the application reads from then on.
func TestFileStoreKeepsTheLinkToAFileThatItCannotUse(t *testing.T) {
	root := t.TempDir()
	dotfile := filepath.Join(root, "dotfiles", "vfox-plus-settings.json")
	path := filepath.Join(root, "config", "settings.json")
	for _, directory := range []string{filepath.Dir(dotfile), filepath.Dir(path)} {
		if err := os.MkdirAll(directory, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	const conflict = "<<<<<<< ours\n" + richSettings
	if err := os.WriteFile(dotfile, []byte(conflict), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dotfile, path); err != nil {
		t.Skipf("no links: %v", err)
	}
	store := settings.JSONFileSettingsStore{Path: path}
	if loaded := store.Load(); !loaded.Equal(settings.DefaultSettings()) {
		t.Errorf("got %#v", loaded)
	}
	if !isLink(path) {
		t.Fatalf("settings.json is not a link any more: %s", modeOf(path))
	}
	kept, err := filepath.Glob(dotfile + ".invalid-*")
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept %v %v", kept, err)
	}
	if got, err := os.ReadFile(kept[0]); err != nil || string(got) != conflict { //nolint:gosec // A file of the test.
		t.Errorf("the kept file holds %q %v", got, err)
	}
	changed := settings.DefaultSettings()
	changed.RailExpanded = true
	if err := store.Save(changed); err != nil {
		t.Fatal(err)
	}
	if !isLink(path) {
		t.Errorf("settings.json is not a link any more: %s", modeOf(path))
	}
	if !(settings.JSONFileSettingsStore{Path: dotfile}.Load().RailExpanded) {
		t.Error("the file of the dotfiles does not hold the change")
	}
}

// What a link leads to is set aside only where it is a file: a link that leads to a
// folder is set aside itself, and the folder stays as it is.
func TestFileStoreSetsAsideALinkToAFolderAndNotTheFolder(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "folder")
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "settings.json")
	if err := os.Symlink(folder, path); err != nil {
		t.Skipf("no links: %v", err)
	}
	(settings.JSONFileSettingsStore{Path: path}).Load()
	if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
		t.Errorf("the folder that the link leads to is not there any more: %v", err)
	}
	if kept, _ := filepath.Glob(path + ".invalid-*"); len(kept) != 1 || !isLink(kept[0]) {
		t.Errorf("kept %v, want the link", kept)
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

// A number that an unknown key holds keeps its digits when the settings are saved again.
func TestAnUnknownLongNumberKeepsItsDigits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"future": 12345678901234567890}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := settings.JSONFileSettingsStore{Path: path}
	if err := store.Save(store.Load()); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(path) //nolint:gosec // The test reads back the file it wrote itself.
	if err != nil || !strings.Contains(string(text), "12345678901234567890") {
		t.Errorf("the digits are lost: %s, %v", text, err)
	}
}
