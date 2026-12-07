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
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// deviceSend is the answer of the server for other devices to a request of the device of session, with a JSON body.
func (ta *testApp) deviceSend(session, method, path, body string) (int, string) {
	ta.t.Helper()
	request, err := http.NewRequest(method, "https://127.0.0.1:"+itoa(ta.web.Status().Port)+path, strings.NewReader(body))
	if err != nil {
		ta.t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	request.Header.Set("Content-Type", "application/json")
	response, err := ta.pairingClient().Do(request)
	if err != nil {
		ta.t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		ta.t.Fatal(err)
	}
	return response.StatusCode, string(answer)
}

// The vfox executable and the environment variables choose the program that the tasks start and what it runs with. A
// paired device does not change them, as the computer answers it (changeOnComputer); the settings of the desktop do, as
// before, and the device reads what they chose.
func TestTheDesktopChangesTheProgramThatRunsWhichAPairedDeviceDoesNot(t *testing.T) {
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, 3000, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.desktop.chosen = "/usr/local/bin/vfox"
	ta.start()
	ta.updateSettings(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, testsupport.FreePort(t) })
	ta.waitFor("other devices", func(status pair.Status) bool { return status.Remote })
	device := ta.pairDevice("", firefoxOnWindows)
	for _, body := range []string{`{"vfoxExecutable":"/tmp/not-vfox"}`, `{"extraEnvironment":{"HTTP_PROXY":"http://proxy.example:3128"}}`} {
		if status, answer := ta.deviceSend(device, http.MethodPut, "/api/settings", body); status != http.StatusForbidden || !strings.Contains(answer, pair.CodeChangeOnComputer) {
			t.Errorf("the device sent %s: %d %s", body, status, answer)
		}
	}
	if current := ta.app.workspace.Settings.Settings(); current.VfoxExecutable != "" || len(current.ExtraEnvironment) != 0 {
		t.Fatalf("the device changed the settings: %+v", current)
	}

	ta.openSettings()
	// The certificate of other devices has a Browse… of its own.
	ta.buttonNear("Executable", "Browse…")
	ta.until("the executable", func() bool { return ta.app.workspace.Settings.Settings().VfoxExecutable == "/usr/local/bin/vfox" })
	ta.settle()
	ta.fill(ta.environmentField(), "HTTP_PROXY=http://proxy.example:8080", false)
	ta.button("Save")
	if got, want := ta.storedEnvironment(), map[string]string{"HTTP_PROXY": "http://proxy.example:8080"}; !maps.Equal(got, want) {
		t.Errorf("the desktop stored %v, want %v", got, want)
	}

	status, body := ta.deviceGet(device, "/api/settings")
	if status != http.StatusOK || !strings.Contains(body, `"vfoxExecutable":"/usr/local/bin/vfox"`) ||
		!strings.Contains(body, `"extraEnvironment":{"HTTP_PROXY":"http://proxy.example:8080"}`) {
		t.Errorf("the device reads %d %s", status, body)
	}
}
