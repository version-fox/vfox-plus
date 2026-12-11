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

package pair_test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/profile/profiletest"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// refusingStore keeps what it saves, and refuses to save while it has a reason, as a folder of the settings that cannot
// be written in does: one that root owns after a run with sudo, a read-only home, a full disk.
type refusingStore struct {
	*settings.MemorySettingsStore
	mu     sync.Mutex
	reason error
}

func (s *refusingStore) refuse(reason error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reason = reason
}

func (s *refusingStore) Save(saved settings.AppSettings) error {
	s.mu.Lock()
	reason := s.reason
	s.mu.Unlock()
	if reason != nil {
		return reason
	}
	return s.MemorySettingsStore.Save(saved)
}

// unsavedModel is the model of the computer that runner plays, whose settings the store keeps, once vfox has said what
// is installed.
func unsavedModel(t *testing.T, store settings.SettingsStore, runner *testsupport.FakeProcessRunner) *state.EnvModel {
	t.Helper()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: runner, SettingsStore: store, Environment: map[string]string{"HOME": t.TempDir()}, OS: "linux",
		Profiles: profiletest.Registry(t, profile.CurrentPlatform()),
		Locator:  vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" }),
		Discover: testsupport.Discover(), FindInstalls: fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	<-workspace.Discover()
	model := workspace.Local
	model.Vfox.EnsureChecked()
	deadline := time.Now().Add(5 * time.Second)
	for !model.Installed.HasValue() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the installed SDKs")
		}
		time.Sleep(2 * time.Millisecond)
	}
	return model
}

// A change of the settings that another device makes, and that cannot be saved, is not answered as made: the device is
// told that the settings could not be saved, and why, with a code that it says in its own words, and the change is used
// all the same until the application ends. It was answered as made, and was gone after a restart. The connections of
// other devices are changed through the host where there is one, and by the server itself where there is none.
func TestAChangeOfTheSettingsThatCannotBeSavedIsAnsweredSo(t *testing.T) {
	for _, through := range []string{"the server", "the host"} {
		t.Run(through, func(t *testing.T) {
			store := &refusingStore{MemorySettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings())}
			model := unsavedModel(t, store, testsupport.FixtureRunner())
			options := pair.Options{Workspace: model.Workspace()}
			if through == "the host" {
				host := pair.NewHost(model.Workspace(), pair.HostOptions{SettingsDir: t.TempDir()})
				t.Cleanup(host.Close)
				options.Control = host
			}
			server, err := pair.NewServer(options)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = server.Close() })
			session := webSession(t, server)
			store.refuse(errors.New("the disk is full"))
			for _, c := range []struct{ path, body string }{
				{"/api/settings", `{"updateMirror":"https://gh-proxy.org/","language":"simplifiedChinese"}`},
				{"/api/web", `{"lightweight":true}`},
			} {
				answer := call(t, http.MethodPut, server.BaseURL()+c.path, session, c.body, nil)
				if answer.status != http.StatusInternalServerError || answer.refusal.Code != pair.CodeSettingsNotSaved ||
					answer.refusal.Params["reason"] != "the disk is full" || !strings.Contains(answer.refusal.Error, "the disk is full") {
					t.Errorf("%s: got %d %s", c.path, answer.status, answer.body)
				}
			}
			current := model.Settings.Settings()
			if current.UpdateMirror != "https://gh-proxy.org/" || current.Language != settings.LanguageSimplifiedChinese || !current.Lightweight {
				t.Errorf("the changes are not used: %+v", current)
			}
			if saved := store.Load(); saved.UpdateMirror != "" || saved.Lightweight {
				t.Errorf("the store holds %+v", saved)
			}
			// Once the store saves again, the same change is answered as made, and is saved with the others.
			store.refuse(nil)
			if answer := call(t, http.MethodPut, server.BaseURL()+"/api/settings", session, `{"updateMirror":"https://gh-proxy.org/"}`, nil); answer.status != http.StatusOK {
				t.Errorf("got %d %s", answer.status, answer.body)
			}
			if saved := store.Load(); saved.UpdateMirror != "https://gh-proxy.org/" || !saved.Lightweight {
				t.Errorf("the store holds %+v", saved)
			}
		})
	}
}

// The projects, the distribution that a plugin lists and the variables of a plugin are kept in the settings too: a change
// of them from another device that cannot be saved is answered settingsNotSaved, and is used. Each was answered as made.
func TestTheProjectsAndTheChoicesOfAPluginThatCannotBeSavedAreAnsweredSo(t *testing.T) {
	store := &refusingStore{MemorySettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings())}
	model := unsavedModel(t, store, javaRunner())
	folder := t.TempDir()
	model.Projects.Keep(folder)
	server := webServer(t, model)
	session := webSession(t, server)
	store.refuse(errors.New("the disk is full"))
	mirror := "https://npmmirror.com/mirrors/node"
	for _, c := range []struct{ method, path, body string }{
		{http.MethodDelete, "/api/projects?path=" + url.QueryEscape(folder), ""},
		{http.MethodPut, "/api/sdks/java/search", `{"value":"tem"}`},
		{http.MethodPut, "/api/sdks/nodejs/variables", `{"key":"VFOX_NODEJS_MIRROR","value":"` + mirror + `"}`},
	} {
		answer := call(t, c.method, server.BaseURL()+c.path, session, c.body, nil)
		if answer.status != http.StatusInternalServerError || answer.refusal.Code != pair.CodeSettingsNotSaved || answer.refusal.Params["reason"] != "the disk is full" {
			t.Errorf("%s %s: got %d %s", c.method, c.path, answer.status, answer.body)
		}
	}
	if projects := model.Preference().Projects; len(projects) != 0 {
		t.Errorf("the project is listed still: %q", projects)
	}
	if search, variable := model.Workspace().RememberedSearch("java"), model.PluginVariable("VFOX_NODEJS_MIRROR"); search != "tem" || variable != mirror {
		t.Errorf("the choices in use are %q and %q", search, variable)
	}
}
