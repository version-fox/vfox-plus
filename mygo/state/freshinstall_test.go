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

package state_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// On a computer on which the application has never saved its settings, the folder
// of the settings, where the lock of the task queue lies (see main.go), does not
// exist yet, and nothing but a change of a setting would make it.
func TestTheFirstTaskOfAFreshInstallationRuns(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".config", "vfox-plus", "settings.json")
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner:        testsupport.FixtureRunner(),
		SettingsStore: settings.JSONFileSettingsStore{Path: settingsPath},
		Environment:   map[string]string{"HOME": home},
		TaskLockPath:  filepath.Join(filepath.Dir(settingsPath), "tasks.lock"),
		Locator:       vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" }),
		FindInstalls:  fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	if _, err := os.Stat(filepath.Dir(settingsPath)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the folder of the settings is there already: %v", err)
	}
	command, err := workspace.Local.Cli.Install("nodejs", "24.11.1")
	if err != nil {
		t.Fatal(err)
	}
	task := workspace.Local.Run(command)
	<-task.Done()
	if message, failed := task.ErrorMessage(); task.Status() != state.TaskSucceeded || failed {
		t.Fatalf("%s: %s", task.Status(), message)
	}
}
