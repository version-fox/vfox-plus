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
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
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
	text, _, err := core.DecodeText(content)
	if err != nil {
		s.keepAside(err)
		return DefaultSettings()
	}
	if strings.TrimSpace(text) == "" {
		return DefaultSettings()
	}
	var data interface{}
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		s.keepAside(err)
		return DefaultSettings()
	}
	if _, ok := data.(map[string]interface{}); !ok {
		s.keepAside(errors.New("it is not a JSON object"))
		return DefaultSettings()
	}
	settings := SettingsFromJSON(data)
	// An unknown key keeps the text it was written with: decoded as a float64, a long number would lose its digits.
	var raw map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &raw) == nil {
		for key := range settings.Unknown {
			if value, ok := raw[key]; ok {
				settings.Unknown[key] = value
			}
		}
	}
	return settings
}

// keepAside renames the settings file that cannot be used, so that the next save
// does not replace it, and says where it is. Where Path is a link to a file, the
// file that it leads to is the one that is renamed, beside itself: the link stays,
// and the next save writes the file anew through it (see Save).
func (s JSONFileSettingsStore) keepAside(reason error) {
	file := s.Path
	if target, err := atomicfile.Target(s.Path); err == nil && target != s.Path {
		// A link that leads to what is no file, such as a folder, is renamed itself.
		if info, err := os.Lstat(target); err == nil && info.Mode().IsRegular() {
			file = target
		}
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	for n := 1; n <= 100; n++ {
		name := file + ".invalid-" + stamp
		if n > 1 {
			name += "-" + strconv.Itoa(n)
		}
		if _, err := os.Lstat(name); err == nil {
			continue
		}
		if err := os.Rename(file, name); err != nil {
			log.Printf("the settings file %s cannot be used (%v) and cannot be kept aside: %v", file, reason, err)
			return
		}
		log.Printf("the settings file %s cannot be used (%v): it was kept as %s, and the defaults are used", file, reason, name)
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
