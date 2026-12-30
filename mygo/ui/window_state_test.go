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

//go:build !e2e

package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestTheWindowIsRememberedNextToTheSettings(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "vfox-plus")
	store := newWindowStates(directory)
	if states, err := store.LoadWindowStates(); states != nil || err != nil {
		t.Fatalf("with no file: %v, %v", states, err)
	}
	want := mygo.WindowState{X: 10, Y: 20, Width: 900, Height: 700, Maximized: true}
	if err := store.SaveWindowStates(map[string]mygo.WindowState{mainWindowState: want}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(directory, "window-state.json")); err != nil {
		t.Fatal(err)
	}
	states, err := newWindowStates(directory).LoadWindowStates()
	if err != nil || states[mainWindowState] != want {
		t.Fatalf("read back %+v, %v", states, err)
	}
	if key := (&App{}).windowStateKey(); key != mainWindowState {
		t.Errorf("the window is remembered as %q", key)
	}
}
