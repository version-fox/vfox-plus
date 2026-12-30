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

package ui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/version-fox/vfox-plus/mygo/internal/atomicfile"
)

// windowStates keeps what mygo remembers of the window (WindowOptions.StateKey), its size, its place
// and whether it was maximized, in window-state.json next to the settings.
type windowStates struct{ path string }

func newWindowStates(settingsDir string) windowStates {
	return windowStates{path: filepath.Join(settingsDir, "window-state.json")}
}

// LoadWindowStates reads the file. Without one there is nothing to restore; mygo takes a file that
// cannot be read the same way, and the next save replaces it.
func (w windowStates) LoadWindowStates() (map[string]mygo.WindowState, error) {
	data, err := os.ReadFile(w.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal(data, &states); err != nil {
		return nil, err
	}
	return states, nil
}

// SaveWindowStates writes the file whole.
func (w windowStates) SaveWindowStates(states map[string]mygo.WindowState) error {
	data, err := json.Marshal(states)
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(w.path, data, atomicfile.Options{DirPerm: 0o700})
}
