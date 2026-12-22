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
	"bytes"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// serveReleases serves the releases of vfox that installing it reads, whose archive holds a script; digested says what the
// release says the archive is, the archive itself when nil.
func (ta *testApp) serveReleases(digested func([]byte) []byte) {
	ta.t.Helper()
	ta.releases.Store(testsupport.VfoxReleases(ta.t, runtime.GOARCH, []byte("#!/bin/sh\n"), digested))
}

// withHome gives the machine of the application a home folder of Linux, /home/u: the folder of a test on a host of Windows
// is none, and no folder of the user is known to install vfox into.
func (ta *testApp) withHome() { ta.environment["HOME"] = "/home/u" }

// withPrograms has programs of the names on the PATH of the machine of the application, such as those of package
// managers.
func (ta *testApp) withPrograms(names ...string) {
	var commands []vfox.CommandPath
	for _, name := range names {
		commands = append(commands, vfox.CommandPath{Name: name, Path: "/usr/bin/" + name})
	}
	ta.commands.Store(&commands)
}

// missingApp is the application on a machine without vfox, which a release server answers.
func missingApp(t *testing.T, digested func([]byte) []byte) *testApp {
	t.Helper()
	runner := testsupport.FixtureRunner()
	runner.SetMissingExecutable(true)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.serveReleases(digested)
	ta.app.workspace.Start()
	ta.until("vfox to be missing", func() bool { return ta.app.model().Vfox.Availability() == state.VfoxNotFound })
	ta.settle()
	return ta
}

// openInstall opens the dialog that installs vfox, once it says what it would install.
func (ta *testApp) openInstall() {
	ta.t.Helper()
	ta.button("Install vfox")
	ta.until("the plan", func() bool { return ta.app.model().Installer.State().Phase == state.InstallPlanned })
	ta.settle()
}

// openInstallDetails is openInstall and the details of the dialog, where the release, the scripts and its page are: the dialog shows
// the plan and the button that carries it out until they are asked for.
func (ta *testApp) openInstallDetails() {
	ta.t.Helper()
	ta.openInstall()
	ta.button("Details")
	ta.settle()
}

// A machine without vfox installs it from the page that says so: the dialog says what goes where, installs it once the
// person agrees, and the application then uses it.
func TestAMachineWithoutVfoxInstallsIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program of the test is a script")
	}
	ta := missingApp(t, nil)
	ta.withPrograms("apt-get", "brew", "bash", "curl")
	ta.openInstall()
	ta.mustContain("vfox 1.1.1 from github.com/version-fox/vfox goes to ")
	ta.mustContain("/.local/bin/vfox")
	if ta.text("Or run in a terminal") {
		t.Fatalf("the scripts are shown before the details are asked for: %q", ta.texts())
	}
	ta.button("Details")
	ta.settle()
	// The ways that need no administrator are listed: the install script of vfox, in the version that is shown,
	// and Homebrew.
	ta.mustText("Or run in a terminal")
	ta.mustText("These need no administrator.")
	ta.mustText("The install script of vfox")
	ta.mustText("Installs into ~/.local/bin. Checks no digest of the download.")
	ta.mustContain("/version-fox/vfox/v1.1.1/install.sh | bash -s -- --user --version 1.1.1)")
	ta.mustText("Homebrew")
	ta.mustText("brew install vfox")
	// The way that needs an administrator is behind "more ways", which a person opens.
	ta.mustText("More ways, which need an administrator")
	if ta.text("apt (its packages are not signed)") || ta.containing("sudo apt-get install vfox") != 0 {
		t.Fatalf("the way that needs an administrator is shown before it is asked for: %q", ta.texts())
	}
	ta.button("More ways, which need an administrator")
	ta.settle()
	ta.mustText("apt (its packages are not signed)")
	ta.mustContain("sudo apt-get install vfox")
	ta.snapshot("install-vfox")
	// What is installed runs.
	ta.runner.SetMissingExecutable(false)
	ta.button("Install")
	ta.until("vfox to be ready", func() bool {
		return ta.app.model().Installer.State().Phase == state.InstallDone && ta.app.model().Vfox.Availability() == state.VfoxReady
	})
	ta.settle()
	ta.mustContain("vfox 1.1.1 is installed at ")
	ta.mustText("Activate it in your shells to use it in a terminal.")
	ta.snapshot("install-vfox-done")
	ta.button("Show terminals")
	ta.mustText("Terminals")
}

// The install script says on a line of its own that it leaves out the update mirror of the settings, which is not an https
// address, so that the person who set the mirror knows that the script comes from GitHub; with an https mirror, which serves
// the script, or with none, there is no such line.
func TestTheInstallDialogSaysThatTheScriptLeavesOutAnHTTPMirror(t *testing.T) {
	const leftOut = "The update mirror is not an https address, so the script comes from GitHub."
	for _, c := range []struct {
		name, mirror string
		says         bool
	}{{"http", "http://gh-proxy.org/", true}, {"https", "https://gh-proxy.org/", false}, {"none", "", false}} {
		t.Run(c.name, func(t *testing.T) {
			ta := missingApp(t, nil)
			ta.withHome()
			ta.withPrograms("bash", "curl")
			ta.updateSettings(func(s *settings.AppSettings) { s.UpdateMirror = c.mirror })
			ta.openInstallDetails()
			ta.mustText("The install script of vfox")
			if ta.text(leftOut) != c.says {
				t.Fatalf("with the mirror %q, the line that it is left out is shown: %v; the dialog shows %q", c.mirror, !c.says, ta.texts())
			}
			if !c.says {
				return
			}
			// The script is that of GitHub, and the note of the script stays as it is, with the line under it.
			ta.mustText("Installs into ~/.local/bin. Checks no digest of the download.")
			ta.mustContain("curl -sSL https://raw.githubusercontent.com/version-fox/vfox/v1.1.1/install.sh | bash -s -- --user --version 1.1.1)")
			ta.snapshot("install-vfox-mirror-left-out")
			ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
			ta.mustText("更新镜像不是 https 地址，所以脚本从 GitHub 获取。")
		})
	}
}

func TestAnInstallThatDoesNotMatchSaysSoAndMayBeTriedAgain(t *testing.T) {
	ta := missingApp(t, func([]byte) []byte { return []byte("other") })
	ta.withHome()
	ta.openInstall()
	ta.button("Install")
	ta.until("the failure", func() bool { return ta.app.model().Installer.State().Phase == state.InstallFailed })
	ta.settle()
	ta.mustContain("does not match the sha256")
	ta.snapshot("install-vfox-failed")
	ta.releases.Store(nil)
	ta.button("Retry")
	ta.until("the second failure", func() bool { return ta.app.model().Installer.State().Phase == state.InstallFailed })
	ta.button("Close")
}

// holdDownloads has the release server hold the downloads of vfox until the gate is closed.
func (ta *testApp) holdDownloads(gate <-chan struct{}) {
	ta.t.Helper()
	inner := ta.releases.Load()
	var held *httptest.Server
	held = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasSuffix(request.URL.Path, ".tar.gz") {
			<-gate
		}
		// The release names the address of its download, which is that of this server.
		answered := httptest.NewRecorder()
		inner.Config.Handler.ServeHTTP(answered, request)
		writer.WriteHeader(answered.Code)
		_, _ = writer.Write(bytes.ReplaceAll(answered.Body.Bytes(), []byte(inner.URL), []byte(held.URL)))
	}))
	ta.t.Cleanup(held.Close)
	ta.releases.Store(held)
}

// An installation of vfox whose dialog was closed says how it ended: where it is installed, or what failed, with the
// button that shows it again.
func TestAnInstallationWhoseDialogWasClosedSaysHowItEnded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program of the test is a script")
	}
	for _, c := range []struct {
		name     string
		digested func([]byte) []byte
	}{
		{"installed", nil},
		{"failed", func([]byte) []byte { return []byte("not the archive") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ta := missingApp(t, c.digested)
			ta.withPrograms("bash", "curl")
			gate := make(chan struct{})
			ta.holdDownloads(gate)
			ta.openInstall()
			ta.runner.SetMissingExecutable(false)
			ta.button("Install")
			ta.button("Close")
			if ta.containing("is installed at") != 0 || ta.text("Installing vfox failed") {
				t.Fatalf("said before it ended: %q", ta.texts())
			}
			close(gate)
			if c.digested == nil {
				ta.until("the notification", func() bool { return ta.containing("vfox 1.1.1 is installed at ") == 1 })
				return
			}
			ta.until("the failure", func() bool { return ta.shows("Installing vfox failed") })
			ta.button("View")
			ta.mustText("Retry")
		})
	}
}

// A person who opens "Advanced" in the dialog and types a version has that release planned, which the install and the scripts
// then take; a word that cannot be a version is refused, and the field follows the language.
func TestTheVersionOfVfoxIsChosenInTheInstallDialog(t *testing.T) {
	ta := missingApp(t, nil)
	ta.withPrograms("bash", "curl")
	ta.serveReleases(nil)
	ta.withHome()
	ta.openInstallDetails()
	if _, ok := ta.find(kit.RoleTextField, "Version"); ok {
		t.Fatal("the choice of the version is shown before it is asked for")
	}
	ta.button("Advanced")
	ta.settle()
	field, ok := ta.find(kit.RoleTextField, "Version")
	if !ok {
		t.Fatalf("the field of the version is not there: %q", ta.texts())
	}
	ta.fill(field, testsupport.FixturesVersion, true)
	ta.until("the release that was typed", func() bool {
		now := ta.app.model().Installer.State()
		return now.Phase == state.InstallPlanned && now.Plan != nil && now.Plan.Version == testsupport.FixturesVersion
	})
	// A release that is not there fails to be planned, and the dialog says so; the latest is planned again with no version.
	field, _ = ta.find(kit.RoleTextField, "Version")
	ta.fill(field, "9.9.9", true)
	ta.until("the failure", func() bool { return ta.app.model().Installer.State().Phase == state.InstallFailed })
}
