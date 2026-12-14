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
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
)

func TestWebInstallerInstallsTheReleaseThatItPlanned(t *testing.T) {
	releases := testsupport.VfoxReleases(t, "amd64", []byte("#!/bin/sh\n"), nil)
	home := t.TempDir()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: testsupport.FixtureRunner(), SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment: map[string]string{"HOME": home}, OS: "linux", FindInstalls: fakemachine.None,
		VfoxReleases: releases.URL + "/latest", HTTPClient: releases.Client(),
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	server := webServer(t, workspace.Local)
	session := webSession(t, server)
	url := server.BaseURL() + "/api/vfox/installer"
	if status, _ := webGet(t, url, ""); status != http.StatusUnauthorized {
		t.Errorf("without a session: %d", status)
	}
	read := func(wanted string) (pair.InstallerDTO, string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			status, text := webGet(t, url, session)
			var dto pair.InstallerDTO
			if status == http.StatusOK {
				decodeJSON(t, text, &dto)
			}
			if dto.Phase == wanted {
				return dto, text
			}
			if status != http.StatusOK || time.Now().After(deadline) {
				t.Fatalf("waiting for %s: %d %s", wanted, status, text)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	planned, text := read("planned")
	if planned.Plan == nil || planned.Plan.Version != "1.1.1" || planned.Plan.Path != home+"/.local/bin/vfox" || planned.Plan.Replaces ||
		!strings.Contains(text, `"commands":[`) || planned.Progress != nil {
		t.Fatalf("%s", text)
	}
	for body, want := range map[string]int{"{}": http.StatusBadRequest, `{"version":"1.0.0"}`: http.StatusConflict} {
		if status, answer := webPost(t, server, session, "/api/vfox/installer", body, ""); status != want {
			t.Errorf("%s: %d %s", body, status, answer)
		}
	}
	if status, answer := webPost(t, server, session, "/api/vfox/installer", `{"version":"1.1.1"}`, "http://evil.example"); status == http.StatusAccepted {
		t.Errorf("from another origin: %d %s", status, answer)
	}
	if status, answer := webPost(t, server, session, "/api/vfox/installer", `{"version":"1.1.1"}`, ""); status != http.StatusAccepted {
		t.Fatalf("%d %s", status, answer)
	}
	if done, text := read("done"); done.Vfox.Availability != "ready" {
		t.Errorf("%s", text)
	}
}

// The ways to install vfox in a terminal are answered with what a client needs to put those that need an administrator
// behind "more ways": each with its ID, whether it needs an administrator, whether its packages are not signed and whether
// the update mirror of the settings serves it. What is false is left out, as before, so that an older client reads it as it
// did.
func TestWebInstallerAnswersTheWaysToInstallInATerminal(t *testing.T) {
	dto, text := answeredWays(t, "https://gh-proxy.org/")
	var got []string
	for _, command := range dto.Plan.Commands {
		got = append(got, command.ID)
	}
	if !slices.Equal(got, []string{"script", "homebrew", "script-system", "apt"}) {
		t.Fatalf("%q in %s", got, text)
	}
	script, brew, apt := dto.Plan.Commands[0], dto.Plan.Commands[1], dto.Plan.Commands[3]
	if script.Administrator || !script.Mirrored || script.MirrorLeftOut || script.Unsigned || !strings.Contains(script.Script, "--user --version 1.1.1 ") ||
		!strings.Contains(script.Script, "https://gh-proxy.org/https://raw.githubusercontent.com/version-fox/vfox/v1.1.1/install.sh") {
		t.Errorf("%+v", script)
	}
	if brew.Administrator || brew.Mirrored || brew.Unsigned || brew.Script != "brew install vfox" || brew.Manager != "Homebrew" {
		t.Errorf("%+v", brew)
	}
	if !apt.Administrator || !apt.Unsigned || apt.Mirrored || apt.Manager != "apt" {
		t.Errorf("%+v", apt)
	}
	// What is false is not said.
	if strings.Count(text, `"administrator"`) != 2 || strings.Count(text, `"unsigned"`) != 1 || strings.Count(text, `"mirrored"`) != 2 ||
		strings.Contains(text, `"mirrorLeftOut"`) {
		t.Errorf("%s", text)
	}
}

// An update mirror of the settings that is not an https address does not serve the install script, which comes from
// GitHub, and the answer says that the mirror is left out, on the script alone, so that a client tells the person who set
// it. Without a mirror, nothing is said of one.
func TestWebInstallerSaysThatTheScriptLeavesOutAnHTTPMirror(t *testing.T) {
	const github = "https://raw.githubusercontent.com/version-fox/vfox/v1.1.1/install.sh | bash -s -- --user --version 1.1.1)"
	dto, text := answeredWays(t, "http://gh-proxy.org/")
	script := dto.Plan.Commands[0]
	if script.ID != "script" || !script.MirrorLeftOut || script.Mirrored || !strings.HasSuffix(script.Script, github) {
		t.Errorf("%+v in %s", script, text)
	}
	if strings.Count(text, `"mirrorLeftOut":true`) != 2 || strings.Contains(text, `"mirrored"`) || strings.Contains(text, "http://") {
		t.Errorf("%s", text)
	}
	dto, text = answeredWays(t, "")
	if script := dto.Plan.Commands[0]; script.MirrorLeftOut || script.Mirrored || strings.Contains(text, `"mirror`) {
		t.Errorf("%+v in %s", script, text)
	}
}

// answeredWays is the answer of the web server of a machine of Linux with bash, curl, Homebrew and apt, whose settings have
// mirror as their update mirror, once the installer has planned, and its text.
func answeredWays(t *testing.T, mirror string) (pair.InstallerDTO, string) {
	t.Helper()
	releases := testsupport.VfoxReleases(t, "amd64", []byte("#!/bin/sh\n"), nil)
	app := settings.DefaultSettings()
	app.UpdateMirror = mirror
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: testsupport.FixtureRunner(), SettingsStore: settings.NewMemorySettingsStore(app),
		Environment: map[string]string{"HOME": t.TempDir()}, OS: "linux", FindInstalls: fakemachine.None,
		FindCommands: func(_ string, names []string) ([]vfox.CommandPath, error) {
			var found []vfox.CommandPath
			for _, name := range names {
				if slices.Contains([]string{"bash", "curl", "brew", "apt-get"}, name) {
					found = append(found, vfox.CommandPath{Name: name, Path: "/usr/bin/" + name})
				}
			}
			return found, nil
		},
		VfoxReleases: releases.URL + "/latest", HTTPClient: releases.Client(),
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	server := webServer(t, workspace.Local)
	session := webSession(t, server)
	var dto pair.InstallerDTO
	var text string
	for deadline := time.Now().Add(5 * time.Second); dto.Phase != "planned"; time.Sleep(5 * time.Millisecond) {
		var status int
		if status, text = webGet(t, server.BaseURL()+"/api/vfox/installer", session); status != http.StatusOK || time.Now().After(deadline) {
			t.Fatalf("%d %s", status, text)
		}
		decodeJSON(t, text, &dto)
	}
	if dto.Plan == nil || len(dto.Plan.Commands) == 0 {
		t.Fatalf("no ways in %s", text)
	}
	return dto, text
}

// A release that cannot be looked for is answered until a client asks to look again: clients read where installing stands
// after each "installer" event, which would otherwise have the computer look again, without end, and never tell of the
// failure. HEAD, which the web interface asks whether the computer installs vfox with, looks for nothing.
func TestWebInstallerKeepsAFailureUntilAskedToLookAgain(t *testing.T) {
	releases := testsupport.VfoxReleases(t, "amd64", []byte("#!/bin/sh\n"), nil)
	var looked atomic.Int32
	var broken atomic.Bool
	broken.Store(true)
	source := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		looked.Add(1)
		if broken.Load() {
			http.Error(writer, "no releases today", http.StatusInternalServerError)
			return
		}
		releases.Config.Handler.ServeHTTP(writer, request)
	}))
	t.Cleanup(source.Close)
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: testsupport.FixtureRunner(), SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment: map[string]string{"HOME": t.TempDir()}, OS: "linux", FindInstalls: fakemachine.None,
		VfoxReleases: source.URL + "/latest", HTTPClient: source.Client(),
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	server := webServer(t, workspace.Local)
	session := webSession(t, server)
	url := server.BaseURL() + "/api/vfox/installer"
	if status, _ := send(t, http.MethodHead, url, session, "", ""); status != http.StatusMethodNotAllowed || looked.Load() != 0 {
		t.Errorf("HEAD: %d, looked %d times", status, looked.Load())
	}
	read := func(path, wanted string) pair.InstallerDTO {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			status, text := webGet(t, url+path, session)
			var dto pair.InstallerDTO
			if status == http.StatusOK {
				decodeJSON(t, text, &dto)
			}
			if dto.Phase == wanted {
				return dto
			}
			if status != http.StatusOK || time.Now().After(deadline) {
				t.Fatalf("waiting for %s: %d %s", wanted, status, text)
			}
			path = ""
			time.Sleep(5 * time.Millisecond)
		}
	}
	if failed := read("", "failed"); failed.Plan != nil || !strings.Contains(failed.Error, "looking for the latest release") {
		t.Errorf("%+v", failed)
	}
	broken.Store(false)
	for range 3 {
		read("", "failed")
	}
	if looked.Load() != 1 {
		t.Errorf("looked %d times", looked.Load())
	}
	if planned := read("?refresh=true", "planned"); planned.Plan.Version != "1.1.1" || looked.Load() != 2 {
		t.Errorf("%+v, looked %d times", planned, looked.Load())
	}
}
