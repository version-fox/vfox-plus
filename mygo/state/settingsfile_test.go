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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// A settings file that starts with a byte order mark, as some editors of Windows
// write it, and holds SSH hosts, projects and variables: changing one setting keeps
// all of it, instead of saving the defaults and the change over the file.
func TestAChangeKeepsWhatASettingsFileWithAByteOrderMarkHolds(t *testing.T) {
	content := "\xef\xbb\xbf" + `{"extraEnvironment":{"VFOX_JAVA_GITHUB_MIRROR":"https://mirror.example/"},"projects":["/work/app"],` +
		`"sshHosts":[{"id":"ssh:dev","name":"dev","destination":"me@dev.example"}],"railExpanded":false}`
	path := filepath.Join(t.TempDir(), "vfox-plus", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	controller := state.NewSettingsController(settings.JSONFileSettingsStore{Path: path})
	controller.Load()
	controller.Update(func(s settings.AppSettings) settings.AppSettings {
		s.RailExpanded = true
		return s
	})
	saved, err := os.ReadFile(path) //nolint:gosec // The file of the test.
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"VFOX_JAVA_GITHUB_MIRROR", "/work/app", "me@dev.example", `"railExpanded":true`} {
		if !strings.Contains(strings.ReplaceAll(string(saved), " ", ""), want) {
			t.Errorf("the file lost %q: %s", want, saved)
		}
	}
}

// A settings file that cannot be parsed is kept when the first change is saved.
func TestAChangeKeepsASettingsFileThatCannotBeParsed(t *testing.T) {
	content := `{"projects":["/work/app"], "sshHosts": [ ,]}`
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	controller := state.NewSettingsController(settings.JSONFileSettingsStore{Path: path})
	controller.Load()
	controller.Update(func(s settings.AppSettings) settings.AppSettings {
		s.RailExpanded = true
		return s
	})
	kept, err := filepath.Glob(path + ".invalid-*")
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept %v %v", kept, err)
	}
	if got, err := os.ReadFile(kept[0]); err != nil || string(got) != content { //nolint:gosec // A file of the test.
		t.Errorf("the kept file holds %q %v", got, err)
	}
	if !(settings.JSONFileSettingsStore{Path: path}.Load().RailExpanded) {
		t.Error("the change is not saved")
	}
}

// slowStore is a store whose first save waits for the test.
type slowStore struct {
	*settings.MemorySettingsStore
	mu      sync.Mutex
	saves   int
	started chan struct{}
	release chan struct{}
}

func (s *slowStore) Save(saved settings.AppSettings) error {
	s.mu.Lock()
	s.saves++
	first := s.saves == 1
	s.mu.Unlock()
	if first {
		close(s.started)
		<-s.release
	}
	return s.MemorySettingsStore.Save(saved)
}

// Two changes at once are saved in order: the older settings never end up in the
// store over the newer ones, however long the save of the older takes.
func TestASlowSaveDoesNotOverwriteALaterChange(t *testing.T) {
	store := &slowStore{
		MemorySettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		started:             make(chan struct{}), release: make(chan struct{}),
	}
	controller := state.NewSettingsController(store)
	var updates sync.WaitGroup
	updates.Go(func() {
		controller.Update(func(s settings.AppSettings) settings.AppSettings {
			s.ExtraEnvironment["ROUND"] = "1"
			return s
		})
	})
	<-store.started
	updates.Go(func() {
		controller.Update(func(s settings.AppSettings) settings.AppSettings {
			s.SSHHosts = append(s.SSHHosts, settings.SSHHost{ID: "ssh:dev", Name: "dev", Destination: "me@dev.example"})
			return s
		})
	})
	// The second change is made while the save of the first has not ended.
	deadline := time.Now().Add(5 * time.Second)
	for len(controller.Settings().SSHHosts) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the second change is not made")
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	close(store.release)
	updates.Wait()
	if got, want := store.Load(), controller.Settings(); !got.Equal(want) || len(got.SSHHosts) != 1 || got.ExtraEnvironment["ROUND"] != "1" {
		t.Errorf("the store holds %+v, the settings %+v", got, want)
	}
}

// Changes made at once from several places, as the routes of the web interface and
// the desktop do, leave the file as the settings are.
func TestChangesAtOnceLeaveTheFileAsTheSettingsAre(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := settings.JSONFileSettingsStore{Path: path}
	controller := state.NewSettingsController(store)
	for round := range 200 {
		var updates sync.WaitGroup
		updates.Go(func() {
			controller.Update(func(s settings.AppSettings) settings.AppSettings {
				s.ExtraEnvironment["ROUND"] = fmt.Sprint(round)
				return s
			})
		})
		updates.Go(func() {
			controller.Update(func(s settings.AppSettings) settings.AppSettings {
				s.Projects = append([]string(nil), fmt.Sprint("/work/", round))
				return s
			})
		})
		updates.Wait()
		if got, want := store.Load(), controller.Settings(); !got.Equal(want) {
			t.Fatalf("round %d: the file holds %+v, the settings %+v", round, got, want)
		}
	}
}
