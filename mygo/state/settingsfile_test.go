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
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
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

// unwritable makes the folder of the settings one that nothing can be written in, as one that root owns after
// a run with sudo, or a disk that is read-only is, and gives the way back.
func unwritable(t *testing.T, directory string) (writable func()) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a folder that root or Windows cannot write in is not made by its mode")
	}
	if err := os.Chmod(directory, 0o500); err != nil { //nolint:gosec // A folder that the test keeps from being written in.
		t.Fatal(err)
	}
	writable = func() {
		if err := os.Chmod(directory, 0o700); err != nil { //nolint:gosec // The folder of the test, as it was.
			t.Fatal(err)
		}
	}
	// The folder of the test is removed after it.
	t.Cleanup(writable)
	return writable
}

// A save that fails is told to who asks. The controller kept the change in memory and wrote one line
// to the log, and every caller told the person that the settings were saved.
func TestASaveThatFailsIsToldAndMadeUpForByTheNext(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "vfox-plus")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "settings.json")
	store := settings.JSONFileSettingsStore{Path: path}
	controller := state.NewSettingsController(store)
	controller.Load()
	if err := controller.SaveError(); err != nil {
		t.Fatalf("nothing was saved yet, and nothing failed: %v", err)
	}
	writable := unwritable(t, directory)

	controller.Update(func(s settings.AppSettings) settings.AppSettings {
		s.UpdateMirror = "https://gh-proxy.org/"
		s.Projects = []string{"/work/app"}
		return s
	})
	err := controller.SaveError()
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("the save failed with %v, and the controller says %v", fs.ErrPermission, err)
	}
	// The change is in memory, as it was, and not in the file.
	if got := controller.Settings(); got.UpdateMirror != "https://gh-proxy.org/" || len(got.Projects) != 1 {
		t.Errorf("the settings are %+v", got)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is there: %v", err)
	}

	// Another change while the folder is as it was fails as well, and says so again.
	controller.Update(func(s settings.AppSettings) settings.AppSettings {
		s.RailExpanded = true
		return s
	})
	if !errors.Is(controller.SaveError(), fs.ErrPermission) {
		t.Errorf("the second save: %v", controller.SaveError())
	}

	// Once the folder can be written in, the next change writes what changed since too.
	writable()
	controller.Update(func(s settings.AppSettings) settings.AppSettings {
		s.Theme = settings.ThemeDark
		return s
	})
	if err := controller.SaveError(); err != nil {
		t.Fatalf("the save after it: %v", err)
	}
	saved := store.Load()
	if saved.UpdateMirror != "https://gh-proxy.org/" || len(saved.Projects) != 1 || !saved.RailExpanded || saved.Theme != settings.ThemeDark {
		t.Errorf("the file holds %+v", saved)
	}
}

// What a save could not write is tried again by a change that changes nothing, as the person does who
// saves again what they typed once they have seen that it was not saved.
func TestAChangeThatChangesNothingTriesAgainWhatCouldNotBeSaved(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "vfox-plus")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	store := settings.JSONFileSettingsStore{Path: filepath.Join(directory, "settings.json")}
	controller := state.NewSettingsController(store)
	writable := unwritable(t, directory)
	change := func(s settings.AppSettings) settings.AppSettings {
		s.UpdateMirror = "https://gh-proxy.org/"
		return s
	}
	controller.Update(change)
	if controller.SaveError() == nil {
		t.Fatal("the save did not fail")
	}
	// The same change again: the folder is still as it was, and it says so.
	controller.Update(change)
	if !errors.Is(controller.SaveError(), fs.ErrPermission) {
		t.Errorf("a second try: %v", controller.SaveError())
	}
	writable()
	controller.Update(change)
	if err := controller.SaveError(); err != nil {
		t.Fatalf("the try after the folder was fixed: %v", err)
	}
	if got := store.Load().UpdateMirror; got != "https://gh-proxy.org/" {
		t.Errorf("the file holds %q", got)
	}
}

// refusingStore is a store that holds nothing, and refuses to save where its error is set.
type refusingStore struct {
	*settings.MemorySettingsStore
	mu  sync.Mutex
	err error
}

func (s *refusingStore) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *refusingStore) Save(saved settings.AppSettings) error {
	s.mu.Lock()
	err := s.err
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return s.MemorySettingsStore.Save(saved)
}

// Whoever listens sees the result of the save when it is told, which is when it fails and when it works again.
func TestTheListenersAreToldWhenASaveFailsAndWhenItWorksAgain(t *testing.T) {
	store := &refusingStore{MemorySettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings())}
	controller := state.NewSettingsController(store)
	var seen []error
	controller.AddListener(func() { seen = append(seen, controller.SaveError()) })
	change := func(s settings.AppSettings) settings.AppSettings {
		s.RailExpanded = !s.RailExpanded
		return s
	}
	last := func() error { return seen[len(seen)-1] }

	controller.Update(change)
	if len(seen) == 0 || last() != nil {
		t.Fatalf("a save that works: %v", seen)
	}
	failure := errors.New("the disk is full")
	store.fail(failure)
	controller.Update(change)
	if !errors.Is(last(), failure) {
		t.Errorf("the last that the listener saw of a save that failed: %v", seen)
	}
	store.fail(nil)
	controller.Update(change)
	if last() != nil || controller.SaveError() != nil {
		t.Errorf("the last that the listener saw of a save that works again: %v, the controller says %v", last(), controller.SaveError())
	}
	// What was loaded is what the store holds: a failure before it is no failure of what is there.
	store.fail(failure)
	controller.Update(change)
	if controller.SaveError() == nil {
		t.Fatal("the save did not fail")
	}
	controller.Load()
	if err := controller.SaveError(); err != nil {
		t.Errorf("after loading: %v", err)
	}
}
