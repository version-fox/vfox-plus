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

package settings

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/version-fox/vfox-plus/mygo/internal/atomicfile"
)

// SettingsStore loads and saves AppSettings.
type SettingsStore interface {
	// Load loads the settings, or returns the defaults if none are stored.
	Load() AppSettings
	// Save persists settings.
	Save(settings AppSettings) error
}

// ErrNoConfigDirectory reports that the environment names no folder to keep the
// settings in.
var ErrNoConfigDirectory = errors.New("vfox-plus has no folder to keep its settings in")

// SettingsPath returns the settings file for environment.
//
// On Unix it is `$XDG_CONFIG_HOME/vfox-plus/settings.json`, where
// `XDG_CONFIG_HOME` defaults to `~/.config` as defined by the XDG Base
// Directory Specification. On Windows it is `%APPDATA%\vfox-plus\settings.json`
// (see settings_windows.go).
//
// The path is a whole one. Where the environment names no folder that is, as for
// a process that starts without HOME, it fails with ErrNoConfigDirectory instead
// of leading to the current directory: the lock of the tasks, the profiles and
// the private key of the server for other devices are kept next to the settings,
// and none of them belongs in whatever folder the application was started in.
func SettingsPath(environment map[string]string, fallbackHome string) (string, error) {
	path := settingsPath(environment, fallbackHome)
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%w: %s", ErrNoConfigDirectory, configDirectoryNeeds)
	}
	return path, nil
}

// JSONFileSettingsStore stores settings as JSON in a file, by default the
// one of SettingsPath.
//
// A file that cannot be read is not fatal: the application then starts with the
// defaults, and keeps the file, renamed (see Load), so that the first change
// that it saves does not replace what the file held.
type JSONFileSettingsStore struct {
	// Path is the settings file.
	Path string
}

// Load implements SettingsStore. The file may start with a byte order mark, as
// some editors of Windows write it (UTF-8, or UTF-16 as PowerShell writes it).
// One that cannot be used, as it cannot be read or is no JSON object, is renamed
// to its name and `.invalid-` and the time, which the log tells, and the defaults
// are the settings; an empty one stands for no settings.
func (s JSONFileSettingsStore) Load() AppSettings {
	content, err := os.ReadFile(s.Path) //nolint:gosec // The path is the settings file.
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultSettings()
	}
	if err != nil {
		s.keepAside(err)
		return DefaultSettings()
	}
	text, err := withoutByteOrderMark(content)
	if err != nil {
		s.keepAside(err)
		return DefaultSettings()
	}
	if len(bytes.TrimSpace(text)) == 0 {
		return DefaultSettings()
	}
	var data interface{}
	if err := json.Unmarshal(text, &data); err != nil {
		s.keepAside(err)
		return DefaultSettings()
	}
	if _, ok := data.(map[string]interface{}); !ok {
		s.keepAside(errors.New("it is not a JSON object"))
		return DefaultSettings()
	}
	return SettingsFromJSON(data)
}

// withoutByteOrderMark is the text of a file that may start with a byte order
// mark, in UTF-8.
func withoutByteOrderMark(content []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(content, []byte{0xEF, 0xBB, 0xBF}):
		return content[3:], nil
	case bytes.HasPrefix(content, []byte{0xFF, 0xFE}):
		return utf16Text(content[2:], binary.LittleEndian)
	case bytes.HasPrefix(content, []byte{0xFE, 0xFF}):
		return utf16Text(content[2:], binary.BigEndian)
	}
	return content, nil
}

// utf16Text is content, whose units are in order, as UTF-8.
func utf16Text(content []byte, order binary.ByteOrder) ([]byte, error) {
	if len(content)%2 != 0 {
		return nil, errors.New("it is UTF-16 that ends within a character")
	}
	units := make([]uint16, len(content)/2)
	for i := range units {
		units[i] = order.Uint16(content[2*i:])
	}
	return []byte(string(utf16.Decode(units))), nil
}

// keepAside renames the settings file that cannot be used, so that the next save
// does not replace it, and says where it is.
func (s JSONFileSettingsStore) keepAside(reason error) {
	stamp := time.Now().UTC().Format("20060102-150405")
	for n := 1; n <= 100; n++ {
		name := s.Path + ".invalid-" + stamp
		if n > 1 {
			name += "-" + strconv.Itoa(n)
		}
		if _, err := os.Lstat(name); err == nil {
			continue
		}
		if err := os.Rename(s.Path, name); err != nil {
			log.Printf("the settings file %s cannot be used (%v) and cannot be kept aside: %v", s.Path, reason, err)
			return
		}
		log.Printf("the settings file %s cannot be used (%v): it was kept as %s, and the defaults are used", s.Path, reason, name)
		return
	}
}

// Save implements SettingsStore. It replaces the file that Path stands for whole,
// so that a crash never leaves a truncated settings file behind: where Path is a
// link, such as one to a file that a dotfile manager keeps, the link stays and the
// file that it leads to is the one that changes. The file keeps the mode that it
// had; a new one is for its owner only (see atomicfile).
func (s JSONFileSettingsStore) Save(settings AppSettings) error {
	content, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(s.Path, append(content, '\n'), atomicfile.Options{KeepPerm: true, DirPerm: 0o750})
}

// MemorySettingsStore keeps settings in memory. Used by tests and as a
// fallback. It is safe for use from several goroutines.
type MemorySettingsStore struct {
	mu        sync.Mutex
	settings  AppSettings
	saveCount int
}

// NewMemorySettingsStore creates a store holding settings.
func NewMemorySettingsStore(settings AppSettings) *MemorySettingsStore {
	return &MemorySettingsStore{settings: settings.Clone()}
}

// Load implements SettingsStore.
func (s *MemorySettingsStore) Load() AppSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings.Clone()
}

// Save implements SettingsStore.
func (s *MemorySettingsStore) Save(settings AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveCount++
	s.settings = settings.Clone()
	return nil
}

// SaveCount returns how often Save was called.
func (s *MemorySettingsStore) SaveCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveCount
}
