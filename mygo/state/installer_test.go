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
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// onDisk runs the vfox of the fake runner for the executables that exist, as the
// machine would.
type onDisk struct{ *testsupport.FakeProcessRunner }

func (r onDisk) Run(executable string, args []string, options core.ProcessOptions) (core.ProcessOutput, error) {
	if _, err := os.Stat(executable); err != nil {
		return core.ProcessOutput{}, &core.ProcessStartError{Executable: executable, Err: err}
	}
	return r.FakeProcessRunner.Run(executable, args, options)
}

// scripts runs the scripts of an environment, which end well and say nothing,
// and keeps them with their input; the vfox of the fake runner runs the others.
type scripts struct {
	*testsupport.FakeProcessRunner
	mu  *sync.Mutex
	ran *[]ran
}

type ran struct {
	args  []string
	input []byte
}

func (r scripts) keep(args []string, options core.ProcessOptions) {
	r.mu.Lock()
	defer r.mu.Unlock()
	*r.ran = append(*r.ran, ran{slices.Clone(args), slices.Clone(options.Input)})
}

func (r scripts) Run(executable string, args []string, options core.ProcessOptions) (core.ProcessOutput, error) {
	if executable == "sh" {
		r.keep(args, options)
		return core.ProcessOutput{}, nil
	}
	return r.FakeProcessRunner.Run(executable, args, options)
}

func (r scripts) Start(executable string, args []string, options core.ProcessOptions, listener core.ProcessListener) (core.RunningProcess, error) {
	if executable == "sh" {
		r.keep(args, options)
		return testsupport.CompletedProcess(core.ProcessOutput{}), nil
	}
	return r.FakeProcessRunner.Start(executable, args, options, listener)
}

// scripted is an environment whose connections run scripts.
type scripted struct {
	*testsupport.FakeEnvironment
	runner core.ProcessRunner
}

func (s scripted) Connect(ctx context.Context) (*env.Connection, error) {
	connection, err := s.FakeEnvironment.Connect(ctx)
	if connection != nil {
		connection.Runner = s.runner
	}
	return connection, err
}

// installerApp is a workspace on a machine whose home is home, that finds vfox
// only in its home and no package manager, whatever the machine that runs the
// test has, and reads the releases of server.
func installerApp(t *testing.T, home, path string, server *httptest.Server) *state.Workspace {
	t.Helper()
	return installerAppWith(t, home, path, server, nil, settings.DefaultSettings())
}

// installerAppWith is installerApp for a machine that has the programs, with the
// settings.
func installerAppWith(t *testing.T, home, path string, server *httptest.Server, programs []string, app settings.AppSettings) *state.Workspace {
	t.Helper()
	environment := map[string]string{"HOME": home, "PATH": path}
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: onDisk{testsupport.FixtureRunner()}, SettingsStore: settings.NewMemorySettingsStore(app),
		Environment: environment, OS: "linux", FindInstalls: fakemachine.None,
		FindCommands: func(_ string, names []string) ([]vfox.CommandPath, error) {
			var found []vfox.CommandPath
			for _, name := range names {
				if slices.Contains(programs, name) {
					found = append(found, vfox.CommandPath{Name: name, Path: "/usr/bin/" + name})
				}
			}
			return found, nil
		},
		Locator: vfox.NewVfoxLocatorFor("linux", environment, func(candidate string) bool {
			return strings.HasPrefix(candidate, home+"/") && vfox.IsExecutableFile(candidate)
		}),
		VfoxReleases: server.URL + "/latest", HTTPClient: server.Client(),
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	return workspace
}

func TestInstallingVfoxPutsItIntoTheHomeOfTheUser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program of the test is a script")
	}
	program := []byte("#!/bin/sh\necho vfox version 1.1.1\n")
	server := testsupport.VfoxReleases(t, runtime.GOARCH, program, nil)
	home := t.TempDir()
	// A vfox that does not run is on the PATH before the folder of the user.
	older := filepath.Join(home, "old", "bin")
	m := installerApp(t, home, older, server).Local
	m.Vfox.Check()
	if m.Vfox.Availability() != state.VfoxNotFound {
		t.Fatalf("%v", m.Vfox.Availability())
	}
	m.UpdatePreference(func(current settings.EnvironmentSettings) settings.EnvironmentSettings {
		current.VfoxExecutable = "/opt/chosen/vfox"
		return current
	})
	if _, err := m.Installer.Install("1.1.1"); !errors.Is(err, state.ErrNotPlanned) {
		t.Errorf("installing without a plan: %v", err)
	}
	var mu sync.Mutex
	var phases []state.InstallPhase
	m.Installer.AddListener(func() {
		mu.Lock()
		defer mu.Unlock()
		if phase := m.Installer.State().Phase; len(phases) == 0 || phases[len(phases)-1] != phase {
			phases = append(phases, phase)
		}
	})
	<-m.Installer.Plan(false)
	planned := m.Installer.State()
	path := home + "/.local/bin/vfox"
	if planned.Phase != state.InstallPlanned || planned.Plan.Version != "1.1.1" || planned.Plan.Path != path || planned.Plan.Replaces ||
		len(planned.Plan.Commands) != 0 || planned.Err != nil {
		t.Fatalf("%+v %+v", planned, planned.Plan)
	}
	if _, err := m.Installer.Install("1.2.0"); !errors.Is(err, state.ErrNotPlanned) {
		t.Errorf("another release: %v", err)
	}
	if err := os.MkdirAll(older, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(older, "vfox"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil { //nolint:gosec // The vfox of the test.
		t.Fatal(err)
	}
	done, err := m.Installer.Install("1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	<-done
	got := m.Installer.State()
	if got.Phase != state.InstallDone {
		t.Fatalf("%+v %v", got, got.Err)
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, program) { //nolint:gosec // A file of the test.
		t.Errorf("%q %v", content, err)
	}
	// The environment runs what was installed, and no longer what was chosen.
	if executable, _ := m.Vfox.Executable(); executable != path || m.Vfox.Availability() != state.VfoxReady || m.Preference().VfoxExecutable != path {
		t.Errorf("%q %v, chosen %q", executable, m.Vfox.Availability(), m.Preference().VfoxExecutable)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []state.InstallPhase{state.InstallPlanning, state.InstallPlanned, state.InstallDownloading, state.InstallWriting, state.InstallDone}
	if !strings.Contains(joinPhases(phases), joinPhases(want)) {
		t.Errorf("phases %v", phases)
	}
}

// The ways to install vfox in a terminal are those that the machine has, the install
// script of vfox first, with the version of the release that is shown, and the ways that
// need an administrator after those that do not.
func TestThePlanListsTheWaysToInstallInATerminal(t *testing.T) {
	server := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), nil)
	state.RunAsRoot(t, false)
	m := installerAppWith(t, t.TempDir(), "", server, []string{"apt-get", "brew", "bash", "curl", "yay"}, settings.DefaultSettings()).Local
	<-m.Installer.Plan(false)
	plan := m.Installer.State().Plan
	if plan == nil {
		t.Fatalf("%+v", m.Installer.State())
	}
	var got []string
	for _, command := range plan.Commands {
		got = append(got, command.ID)
		if command.Administrator != (command.ID == "apt" || command.ID == "aur" || command.ID == "script-system") {
			t.Errorf("%s: administrator %v", command.ID, command.Administrator)
		}
	}
	if !slices.Equal(got, []string{"script", "homebrew", "script-system", "apt", "aur"}) {
		t.Fatalf("%q", got)
	}
	want := `(cd "$(mktemp -d)" && curl -sSL https://raw.githubusercontent.com/version-fox/vfox/v1.1.1/install.sh | bash -s -- --user --version 1.1.1)`
	if script := plan.Commands[0]; script.Script != want || script.Mirrored || script.MirrorLeftOut {
		t.Errorf("%+v", script)
	}
	if apt := plan.Commands[3]; !strings.Contains(apt.Script, "| sudo tee") || !apt.Unsigned {
		t.Errorf("%+v", apt)
	}
}

// The update mirror of the settings goes to the script, which is fetched through it and
// downloads through it, as vfox documents it.
func TestTheInstallScriptGoesThroughTheUpdateMirror(t *testing.T) {
	server := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), nil)
	app := settings.DefaultSettings()
	app.UpdateMirror = "https://gh-proxy.org/"
	m := installerAppWith(t, t.TempDir(), "", server, []string{"bash", "curl"}, app).Local
	<-m.Installer.Plan(false)
	plan := m.Installer.State().Plan
	if plan == nil || len(plan.Commands) != 2 {
		t.Fatalf("%+v", m.Installer.State())
	}
	want := `(cd "$(mktemp -d)" && curl -sSL https://gh-proxy.org/https://raw.githubusercontent.com/version-fox/vfox/v1.1.1/install.sh | ` +
		`bash -s -- --user --version 1.1.1 --vfox-installer-github-base-url=https://gh-proxy.org/https://github.com)`
	if command := plan.Commands[0]; command.Script != want || !command.Mirrored || command.MirrorLeftOut {
		t.Errorf("got %+v, want %q", command, want)
	}
}

// An update mirror of the settings at an http address does not serve the script, which comes from GitHub, and the plan
// says that the mirror is left out, which the dialogs tell the person who set it.
func TestThePlanSaysThatTheInstallScriptLeavesOutAnHTTPMirror(t *testing.T) {
	server := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), nil)
	app := settings.DefaultSettings()
	app.UpdateMirror = "http://gh-proxy.org/"
	m := installerAppWith(t, t.TempDir(), "", server, []string{"bash", "curl", "brew"}, app).Local
	<-m.Installer.Plan(false)
	plan := m.Installer.State().Plan
	if plan == nil || len(plan.Commands) != 3 {
		t.Fatalf("%+v", m.Installer.State())
	}
	want := `(cd "$(mktemp -d)" && curl -sSL https://raw.githubusercontent.com/version-fox/vfox/v1.1.1/install.sh | bash -s -- --user --version 1.1.1)`
	if script := plan.Commands[0]; script.ID != "script" || script.Script != want || script.Mirrored || !script.MirrorLeftOut {
		t.Errorf("got %+v, want %q with the mirror left out", script, want)
	}
	// Homebrew has nothing to do with the mirror.
	if brew := plan.Commands[1]; brew.ID != "homebrew" || brew.MirrorLeftOut || brew.Mirrored {
		t.Errorf("%+v", brew)
	}
}

// Where the application runs as root, nothing needs sudo: not in a container, which has none.
func TestTheWaysToInstallOfARootNeedNoSudo(t *testing.T) {
	server := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), nil)
	state.RunAsRoot(t, true)
	m := installerAppWith(t, t.TempDir(), "", server, []string{"apt-get", "dnf", "yay", "bash", "curl"}, settings.DefaultSettings()).Local
	<-m.Installer.Plan(false)
	var got []string
	for _, command := range m.Installer.State().Plan.Commands {
		got = append(got, command.ID)
		if strings.Contains(command.Script, "sudo") {
			t.Errorf("%s: %q", command.ID, command.Script)
		}
	}
	if !slices.Equal(got, []string{"script", "script-system", "apt", "dnf"}) {
		t.Errorf("%q", got)
	}
}

func joinPhases(phases []state.InstallPhase) string {
	var words []string
	for _, phase := range phases {
		words = append(words, string(phase))
	}
	return strings.Join(words, " ")
}

func TestADownloadThatDoesNotMatchIsNotInstalled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program of the test is a script")
	}
	server := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), func([]byte) []byte { return []byte("other") })
	home := t.TempDir()
	m := installerApp(t, home, "", server).Local
	<-m.Installer.Plan(false)
	done, err := m.Installer.Install("1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	<-done
	got := m.Installer.State()
	if got.Phase != state.InstallFailed || got.Err == nil || !strings.Contains(got.Err.Error(), "sha256") || got.Plan == nil {
		t.Fatalf("%+v %v", got, got.Err)
	}
	if _, err := os.Stat(home + "/.local/bin/vfox"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%v", err)
	}
	// The same plan may be tried again, and planning again keeps nothing of it.
	if done, err := m.Installer.Install("1.1.1"); err != nil {
		t.Error(err)
	} else {
		<-done
	}
	<-m.Installer.Plan(true)
	if got := m.Installer.State(); got.Phase != state.InstallPlanned || got.Err != nil {
		t.Errorf("%+v", got)
	}
}

// While the latest release is looked for again, nothing is installed, which the
// caller is told: the release may be another.
func TestNothingIsInstalledWhileTheReleaseIsLookedForAgain(t *testing.T) {
	releases := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), nil)
	looking := make(chan struct{})
	var held atomic.Bool
	source := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if held.Load() {
			<-looking
		}
		releases.Config.Handler.ServeHTTP(writer, request)
	}))
	t.Cleanup(source.Close)
	m := installerApp(t, t.TempDir(), "", source).Local
	<-m.Installer.Plan(false)
	held.Store(true)
	again := m.Installer.Plan(true)
	if _, err := m.Installer.Install("1.1.1"); !errors.Is(err, state.ErrNotPlanned) {
		t.Errorf("installing while looking: %v", err)
	}
	close(looking)
	<-again
	if got := m.Installer.State(); got.Phase != state.InstallPlanned {
		t.Errorf("%+v %v", got, got.Err)
	}
}

func TestInstallingVfoxInAnotherEnvironment(t *testing.T) {
	server := testsupport.VfoxReleases(t, "arm64", []byte("#!/bin/sh\n"), nil)
	var mu sync.Mutex
	var ranInside []ran
	inside := scripts{FakeProcessRunner: testsupport.FixtureRunner(), mu: &mu, ran: &ranInside}
	fake := testsupport.NewFakeEnvironment(
		env.Info{ID: "container:b", Kind: env.KindContainer, Name: "b", Running: true}, inside.FakeProcessRunner, "/root")
	fake.SetExecutable("")
	box := scripted{fake, inside}
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner: testsupport.FixtureRunner(), SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment: map[string]string{"HOME": "/home/u"}, Discover: testsupport.Discover(box), FindInstalls: fakemachine.None,
		VfoxReleases: server.URL + "/latest", HTTPClient: server.Client(),
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	<-workspace.Discover()
	m := model(t, workspace, "container:b")
	m.Vfox.EnsureChecked()
	if m.Vfox.Availability() != state.VfoxNotFound {
		t.Fatalf("%v %v", m.Vfox.Availability(), m.Vfox.Error())
	}
	<-m.Installer.Plan(false)
	planned := m.Installer.State()
	if planned.Phase != state.InstallPlanned || planned.Plan.Path != "/root/.local/bin/vfox" {
		t.Fatalf("%+v %v", planned.Plan, planned.Err)
	}
	// What the script of the environment found out, besides the file there: the ways
	// follow the environment, whose user it asked.
	mu.Lock()
	asked := slices.IndexFunc(ranInside, func(r ran) bool { return len(r.args) == 4 && strings.Contains(r.args[1], "id -u") })
	if asked < 0 || ranInside[asked].args[3] != "/root/.local/bin/vfox" {
		t.Errorf("%+v", ranInside)
	}
	mu.Unlock()
	done, err := m.Installer.Install("1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	<-done
	got := m.Installer.State()
	if got.Phase != state.InstallDone || m.Vfox.Availability() != state.VfoxReady || m.Preference().VfoxExecutable != "/root/.local/bin/vfox" {
		t.Fatalf("%+v %v %v", got, got.Err, m.Preference())
	}
	mu.Lock()
	defer mu.Unlock()
	written := slices.IndexFunc(ranInside, func(r ran) bool { return len(r.args) == 6 && r.args[3] == "/root/.local/bin" })
	if written < 0 || ranInside[written].args[4] != "vfox" || ranInside[written].args[5] != "10" || string(ranInside[written].input) != "#!/bin/sh\n" {
		t.Errorf("%+v", ranInside)
	}
}

// answering is an environment whose script, which asks whether vfox is there and whether
// the user is root, says what answer says.
type answering struct {
	*testsupport.FakeProcessRunner
	answer string
}

func (r answering) Run(executable string, args []string, options core.ProcessOptions) (core.ProcessOutput, error) {
	if executable == "sh" && len(args) == 4 && strings.Contains(args[1], "id -u") {
		return core.ProcessOutput{Stdout: r.answer}, nil
	}
	return r.FakeProcessRunner.Run(executable, args, options)
}

// The ways to install vfox in a terminal of another environment are those of its user: a
// package manager needs sudo there unless that user is root, which the environment says.
func TestTheWaysToInstallInAnotherEnvironmentAreThoseOfItsUser(t *testing.T) {
	server := testsupport.VfoxReleases(t, "arm64", []byte("#!/bin/sh\n"), nil)
	for answer, want := range map[string]string{
		"":              "sudo",
		"there\n":       "sudo",
		"root\n":        "no sudo",
		"there\nroot\n": "no sudo",
	} {
		inside := testsupport.FixtureRunner()
		fake := testsupport.NewFakeEnvironment(env.Info{ID: "container:u", Kind: env.KindContainer, Name: "u", Running: true}, inside, "/home/u")
		fake.SetExecutable("")
		box := scripted{fake, answering{inside, answer}}
		workspace := state.NewWorkspace(state.WorkspaceOptions{
			Runner: testsupport.FixtureRunner(), SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
			Environment: map[string]string{"HOME": "/home/me"}, Discover: testsupport.Discover(box), FindInstalls: fakemachine.None,
			FindCommands: func(string, []string) ([]vfox.CommandPath, error) {
				return []vfox.CommandPath{{Name: "apt-get", Path: "/usr/bin/apt-get"}, {Name: "bash", Path: "/bin/bash"}, {Name: "curl", Path: "/usr/bin/curl"}}, nil
			},
			VfoxReleases: server.URL + "/latest", HTTPClient: server.Client(),
		})
		t.Cleanup(workspace.Dispose)
		workspace.Start()
		<-workspace.Discover()
		m := model(t, workspace, "container:u")
		m.Vfox.EnsureChecked()
		<-m.Installer.Plan(false)
		plan := m.Installer.State().Plan
		if plan == nil || len(plan.Commands) != 3 {
			t.Fatalf("%q: %+v %v", answer, m.Installer.State(), m.Installer.State().Err)
		}
		if plan.Replaces != strings.Contains(answer, "there") {
			t.Errorf("%q: replaces %v", answer, plan.Replaces)
		}
		if got := strings.Contains(plan.Commands[2].Script, "sudo"); got != (want == "sudo") {
			t.Errorf("%q: %q", answer, plan.Commands[2].Script)
		}
	}
}

// A person may choose the version of vfox to install: its release is looked for by its tag, what cannot be a version is
// refused, and an empty version is the latest again.
func TestAVersionOfVfoxCanBeChosenToInstall(t *testing.T) {
	server := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), nil)
	m := installerAppWith(t, t.TempDir(), "", server, []string{"bash", "curl"}, settings.DefaultSettings()).Local
	<-m.Installer.Plan(false)
	if _, err := m.Installer.Choose("1 0; rm"); !errors.Is(err, state.ErrBadVersion) {
		t.Errorf("a word of a shell is a version: %v", err)
	}
	done, err := m.Installer.Choose("v" + testsupport.FixturesVersion)
	if err != nil {
		t.Fatal(err)
	}
	<-done
	if got := m.Installer.State(); got.Phase != state.InstallPlanned || got.Plan.Version != testsupport.FixturesVersion {
		t.Errorf("the version that was chosen is not planned: %+v", got)
	}
	done, err = m.Installer.Choose("9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	<-done
	if got := m.Installer.State(); got.Phase != state.InstallFailed {
		t.Errorf("a release that is not there is planned: %+v", got)
	}
	done, _ = m.Installer.Choose("")
	<-done
	if got := m.Installer.State(); got.Phase != state.InstallPlanned {
		t.Errorf("the latest is not planned again: %+v", got)
	}
}

// A choice is for the dialog in which it was made: clearing it plans the latest again, and a version is not chosen while one installs.
func TestTheChoiceOfAVersionIsForgotten(t *testing.T) {
	server := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), nil)
	m := installerAppWith(t, t.TempDir(), "", server, []string{"bash", "curl"}, settings.DefaultSettings()).Local
	done, _ := m.Installer.Choose("9.9.9")
	<-done
	if got := m.Installer.State(); got.Phase != state.InstallFailed {
		t.Fatalf("a release that is not there is planned: %+v", got)
	}
	m.Installer.ClearChoice()
	deadline := time.Now().Add(10 * time.Second)
	for m.Installer.State().Phase != state.InstallPlanned && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := m.Installer.State(); got.Phase != state.InstallPlanned {
		t.Errorf("the latest is not planned again once the choice is cleared: %+v", got)
	}
}

// A release of another version than the one that was chosen is refused, not installed in its place.
func TestAReleaseOfAnotherVersionThanChosenIsRefused(t *testing.T) {
	server := testsupport.VfoxReleases(t, runtime.GOARCH, []byte("#!/bin/sh\n"), nil)
	m := installerAppWith(t, t.TempDir(), "", server, []string{"bash", "curl"}, settings.DefaultSettings()).Local
	// The test server answers the version of its fixtures to the tag of that version only; ask for a tag it answers for another.
	other := "0.0.1"
	if testsupport.FixturesVersion == other {
		other = "0.0.2"
	}
	done, err := m.Installer.Choose(other)
	if err != nil {
		t.Fatal(err)
	}
	<-done
	got := m.Installer.State()
	if got.Phase != state.InstallFailed || got.Err == nil || !strings.Contains(got.Err.Error(), "the release that came is vfox "+testsupport.FixturesVersion) {
		t.Errorf("a release that was not asked for is planned: %+v", got)
	}
}
