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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/profile"
	"github.com/version-fox/vfox-plus/mygo/core/profile/profiletest"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// coldModel is testModel without the wait for the installed SDKs: the model of a computer that was asked nothing yet, which is
// what a device meets when it asks for a plan before anything else did.
func coldModel(t *testing.T, runner *testsupport.FakeProcessRunner) *state.EnvModel {
	t.Helper()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner:        runner,
		SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment:   map[string]string{"HOME": t.TempDir()},
		OS:            "linux",
		Profiles:      profiletest.Registry(t, profile.CurrentPlatform()),
		Locator: vfox.NewVfoxLocator(map[string]string{},
			func(path string) bool { return path == "/usr/bin/vfox" }),
		Discover:     testsupport.Discover(),
		FindInstalls: fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	<-workspace.Discover()
	workspace.Local.Vfox.EnsureChecked()
	return workspace.Local
}

// planEntries is the body of a request for a plan.
func planEntries(t *testing.T, list ...pair.PlanEntryDTO) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"entries": list})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// calling is the call of a route of a server by a session.
func calling(t *testing.T, server *pair.Server, session string) func(method, path, body string) (int, string) {
	t.Helper()
	return func(method, path, body string) (int, string) {
		t.Helper()
		return send(t, method, server.BaseURL()+path, session, body, "")
	}
}

func TestWebAPlanWaitsForWhatVfoxSaysOfAComputerThatWasAskedNothing(t *testing.T) {
	runner := testsupport.FixtureRunner()
	// The list of the installed SDKs does not come until the test lets it, as it does not of a computer that has many.
	gate := make(chan struct{})
	var open sync.Once
	t.Cleanup(func() { open.Do(func() { close(gate) }) })
	runner.OnDynamic("list", func() core.ProcessOutput {
		<-gate
		return testsupport.FixtureOutput("list", 0)
	})
	model := coldModel(t, runner)
	if model.Installed.HasValue() {
		t.Fatal("the installed SDKs are loaded")
	}
	server := webServer(t, model)
	session := webSession(t, server)
	body := planEntries(t, pair.PlanEntryDTO{Sdk: "nodejs", Version: "24.11.1", Scope: "global"})
	var status int
	var text string
	var failure error
	answered := make(chan struct{})
	// The goroutine stops nothing (see exchange): the test reads what it brought once it is told that it is done.
	go func() {
		defer close(answered)
		status, text, failure = exchange(http.MethodPost, server.BaseURL()+"/api/plan", session, body, "")
	}()
	select {
	case <-answered:
		t.Fatalf("the plan was made before vfox said what is installed: %d %s (%v)", status, text, failure)
	case <-time.After(300 * time.Millisecond):
	}
	open.Do(func() { close(gate) })
	select {
	case <-answered:
	case <-time.After(20 * time.Second):
		t.Fatal("no plan")
	}
	if failure != nil {
		t.Fatal(failure)
	}
	// Node.js 24.11.1 is installed and in effect: nothing is added, installed or used, and what a use would replace is said.
	var plan pair.PlanDTO
	decodeJSON(t, text, &plan)
	if status != http.StatusOK || len(plan.Commands) != 0 || len(plan.Plugins) != 1 || !plan.Plugins[0].Added || len(plan.Uses) != 1 || !plan.Uses[0].Same || plan.Uses[0].Was != "24.11.1" {
		t.Fatalf("%d %s", status, text)
	}
}

func TestWebAPlanIsRefusedWhereVfoxCannotSayWhatIsInstalled(t *testing.T) {
	runner := testsupport.FixtureRunner().On("list", core.ProcessOutput{ExitCode: 1, Stderr: "cannot read the folder of the SDKs\n"})
	model := coldModel(t, runner)
	server := webServer(t, model)
	call := calling(t, server, webSession(t, server))
	// A list that cannot be read is no empty one: a plan of nothing would add what is there, and take it away when taken back.
	body := planEntries(t, pair.PlanEntryDTO{Sdk: "nodejs", Version: "24.11.1", Scope: "global"})
	for _, path := range []string{"/api/plan", "/api/plan/apply"} {
		if status, text := call(http.MethodPost, path, body); status != http.StatusBadGateway || !strings.Contains(text, "cannot read the folder of the SDKs") {
			t.Errorf("%s: %d %s", path, status, text)
		}
	}
	if status, text := call(http.MethodGet, "/api/tasks", ""); status != http.StatusOK || !strings.Contains(text, "[]") {
		t.Errorf("nothing was queued: %d %s", status, text)
	}
}

func TestWebAUseInAProjectThatCannotBeReadIsAProblemOfItsEntry(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	call := calling(t, server, webSession(t, server))
	folder := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	// The project asks for 22.21.0, which its file says and which cannot be read: what an undo would put back is not known.
	if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte("[tools\nnodejs = \"22.21.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := model.Projects.Add(folder); err != nil {
		t.Fatal(err)
	}
	body := planEntries(t, pair.PlanEntryDTO{Sdk: "nodejs", Version: "24.11.1", Scope: "project", Project: folder})
	status, text := call(http.MethodPost, "/api/plan", body)
	var plan pair.PlanDTO
	decodeJSON(t, text, &plan)
	if status != http.StatusOK || len(plan.Uses) != 0 || len(plan.Commands) != 0 || len(plan.Problems) != 1 || plan.Problems[0].Entry.Project != folder {
		t.Fatalf("%d %s", status, text)
	}
	// The computer read the file, and says why it cannot be: that it has not read it yet would be the answer of a plan that
	// did not wait.
	if reason := plan.Problems[0].Reason; !strings.Contains(reason, ".vfox.toml") {
		t.Errorf("%q", reason)
	}
	if status, text := call(http.MethodPost, "/api/plan/apply", body); status != http.StatusConflict || !strings.Contains(text, "planEmpty") {
		t.Errorf("a use that is not planned is not applied: %d %s", status, text)
	}
}

// runOfPlan applies the entries and returns the run.
func runOfPlan(t *testing.T, call func(method, path, body string) (int, string), entries ...pair.PlanEntryDTO) pair.PlanRunDTO {
	t.Helper()
	status, text := call(http.MethodPost, "/api/plan/apply", planEntries(t, entries...))
	var run pair.PlanRunDTO
	decodeJSON(t, text, &run)
	if status != http.StatusCreated || run.ID == "" {
		t.Fatalf("apply: %d %s", status, text)
	}
	return run
}

// undoOnce asks for the undo of the run, and returns what it answers.
func undoOnce(t *testing.T, call func(method, path, body string) (int, string), id string) (int, string, pair.PlanTasksDTO) {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"id": id})
	status, text := call(http.MethodPost, "/api/plan/undo", string(raw))
	var undo pair.PlanTasksDTO
	if status == http.StatusCreated {
		decodeJSON(t, text, &undo)
	}
	return status, text, undo
}

// undoUntil asks for the undo of the run again until it deals with tasks, which it does when they have ended.
func undoUntil(t *testing.T, call func(method, path, body string) (int, string), id string) pair.PlanTasksDTO {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		status, text, undo := undoOnce(t, call, id)
		if status != http.StatusCreated {
			t.Fatalf("undo: %d %s", status, text)
		}
		if len(undo.Undone) > 0 {
			return undo
		}
		if time.Now().After(deadline) {
			t.Fatalf("no task was dealt with: %s", text)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// settled waits until the tasks of model are over with. A task says that it succeeded before the queue has read what it left
// installed, which its undo compares with: a test that changes that in between changes what the task is taken to have set.
func settled(t *testing.T, model *state.EnvModel) {
	t.Helper()
	for _, task := range model.Tasks.Tasks() {
		select {
		case <-task.Done():
		case <-time.After(10 * time.Second):
			t.Fatalf("timed out waiting for %q", task.Command.CommandLine())
		}
	}
	// The end of a task reads the installed SDKs again, which a test that holds the reads must not take for one of its own.
	<-model.Installed.EnsureLoaded()
}

func commandsOf(tasks []pair.TaskDTO) []string {
	var lines []string
	for _, task := range tasks {
		lines = append(lines, task.CommandLine)
	}
	return lines
}

func TestWebAPlanIsTakenBackTaskByTask(t *testing.T) {
	runner := testsupport.FixtureRunner()
	// The second task is held until the test lets it end, so that the first one is taken back while it has not.
	hold := make(chan struct{})
	var release sync.Once
	t.Cleanup(func() { release.Do(func() { close(hold) }) })
	runner.OnDynamic("use --global nodejs@22.21.0", func() core.ProcessOutput {
		<-hold
		return core.ProcessOutput{}
	})
	model := testModel(t, runner)
	server := webServer(t, model)
	call := calling(t, server, webSession(t, server))
	run := runOfPlan(t, call,
		pair.PlanEntryDTO{Sdk: "maven", Version: "3.8.9", Scope: "global"},
		pair.PlanEntryDTO{Sdk: "nodejs", Version: "22.21.0", Scope: "global"})
	if len(run.Tasks) != 2 {
		t.Fatalf("%+v", run.Tasks)
	}
	maven, nodejs := run.Tasks[0].ID, run.Tasks[1].ID

	// The first task succeeded and the second has not ended: the first is taken back, and the run is not, for the second may
	// still succeed. The answer says which task it dealt with.
	first := undoUntil(t, call, run.ID)
	if !slices.Equal(first.Undone, []int{maven}) || !slices.Equal(commandsOf(first.Tasks), []string{"vfox use --global maven@3.9.16"}) || len(first.Skipped) != 0 {
		t.Fatalf("%+v", first)
	}
	if status, text, again := undoOnce(t, call, run.ID); status != http.StatusCreated || len(again.Tasks) != 0 || len(again.Undone) != 0 {
		t.Fatalf("a run with a task that has not ended is not taken back: %d %s", status, text)
	}

	release.Do(func() { close(hold) })
	// The task that ended since is taken back by the next undo, and the first is not taken back again.
	second := undoUntil(t, call, run.ID)
	if !slices.Equal(second.Undone, []int{nodejs}) || !slices.Equal(commandsOf(second.Tasks), []string{"vfox use --global nodejs@24.11.1"}) {
		t.Fatalf("%+v", second)
	}
	if status, text, _ := undoOnce(t, call, run.ID); status != http.StatusConflict || !strings.Contains(text, "planUndone") {
		t.Errorf("every task that succeeded was taken back: %d %s", status, text)
	}
}

// A run is said to be taken back (409 planUndone) once its undo dealt with a task, and none that succeeded is left: a run in which no
// task succeeded never dealt with one, so that it is never said to be taken back. Every undo of it answers 201 with no task, which is
// also what an undo answers for a run whose tasks have not ended, and a client that waits for 409 to know that there is nothing to
// take back waits for ever.
func TestWebAPlanInWhichNoTaskSucceededIsNeverSaidToBeTakenBack(t *testing.T) {
	runner := testsupport.FixtureRunner()
	// Every use of the plan fails, so that nothing of the run is left to take back.
	runner.On("use --global maven@3.8.9", core.ProcessOutput{ExitCode: 1, Stderr: "cannot use it\n"})
	runner.On("use --global nodejs@22.21.0", core.ProcessOutput{ExitCode: 1, Stderr: "cannot use it\n"})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	call := calling(t, server, session)
	run := runOfPlan(t, call,
		pair.PlanEntryDTO{Sdk: "maven", Version: "3.8.9", Scope: "global"},
		pair.PlanEntryDTO{Sdk: "nodejs", Version: "22.21.0", Scope: "global"})
	if len(run.Tasks) != 2 {
		t.Fatalf("%+v", run.Tasks)
	}
	for _, task := range run.Tasks {
		waitTaskStatus(t, server, session, fmt.Sprintf(`{"id":%d}`, task.ID), `"status":"failed"`)
	}
	for i := 1; i <= 3; i++ {
		status, text, undo := undoOnce(t, call, run.ID)
		if status != http.StatusCreated || len(undo.Tasks) != 0 || len(undo.Undone) != 0 || len(undo.Skipped) != 0 || !strings.Contains(text, `"tasks":[]`) {
			t.Fatalf("undo %d of a run in which no task succeeded: %d %s", i, status, text)
		}
	}
	// Nothing was queued to take back what did not happen: the two uses are all that vfox was asked to use.
	if calls := runner.Calls("use"); len(calls) != 2 {
		t.Errorf("%+v", calls)
	}
	if calls := runner.Calls("unuse"); len(calls) != 0 {
		t.Errorf("%+v", calls)
	}
}

// The boundary of it: a run in which one task succeeded and one failed is taken back by one undo, which deals with the task that
// succeeded and leaves the other, and it is said to be taken back from then on.
func TestWebAPlanOfWhichOneTaskSucceededIsTakenBackOnce(t *testing.T) {
	runner := testsupport.FixtureRunner()
	runner.On("use --global maven@3.8.9", core.ProcessOutput{ExitCode: 1, Stderr: "cannot use it\n"})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	call := calling(t, server, session)
	run := runOfPlan(t, call,
		pair.PlanEntryDTO{Sdk: "maven", Version: "3.8.9", Scope: "global"},
		pair.PlanEntryDTO{Sdk: "nodejs", Version: "22.21.0", Scope: "global"})
	if len(run.Tasks) != 2 {
		t.Fatalf("%+v", run.Tasks)
	}
	maven, nodejs := run.Tasks[0].ID, run.Tasks[1].ID
	waitTaskStatus(t, server, session, fmt.Sprintf(`{"id":%d}`, maven), `"status":"failed"`)
	waitTaskStatus(t, server, session, fmt.Sprintf(`{"id":%d}`, nodejs), `"status":"succeeded"`)
	settled(t, model)
	undo := undoUntil(t, call, run.ID)
	if !slices.Equal(undo.Undone, []int{nodejs}) || !slices.Equal(commandsOf(undo.Tasks), []string{"vfox use --global nodejs@24.11.1"}) || len(undo.Skipped) != 0 {
		t.Fatalf("%+v", undo)
	}
	if status, text, _ := undoOnce(t, call, run.ID); status != http.StatusConflict || !strings.Contains(text, "planUndone") {
		t.Errorf("the task that succeeded was taken back: %d %s", status, text)
	}
}

func TestWebAPlanSaysWhatItsUndoDoesNotTakeBack(t *testing.T) {
	var broken atomic.Bool
	runner := testsupport.FixtureRunner()
	runner.OnDynamic("list", func() core.ProcessOutput {
		if broken.Load() {
			return core.ProcessOutput{ExitCode: 1, Stderr: "cannot read the folder of the SDKs\n"}
		}
		return testsupport.FixtureOutput("list", 0)
	})
	// The installation succeeds, and the SDKs cannot be read after it: what it added is not known, and a version that is
	// guessed is a version that may be the person's.
	runner.OnDynamic("install --yes nodejs@latest", func() core.ProcessOutput {
		broken.Store(true)
		return core.ProcessOutput{}
	})
	model := testModel(t, runner)
	server := webServer(t, model)
	call := calling(t, server, webSession(t, server))
	run := runOfPlan(t, call, pair.PlanEntryDTO{Sdk: "nodejs", Version: "latest"})
	undo := undoUntil(t, call, run.ID)
	if len(undo.Tasks) != 0 || !slices.Equal(undo.Undone, []int{run.Tasks[0].ID}) || len(undo.Skipped) != 1 {
		t.Fatalf("%+v", undo)
	}
	if skipped := undo.Skipped[0]; skipped.Task != run.Tasks[0].ID || skipped.Line != "vfox install --yes nodejs@latest" || skipped.Reason != "unknown" || skipped.Message == "" {
		t.Errorf("%+v", skipped)
	}
	if calls := runner.Calls("uninstall"); len(calls) != 0 {
		t.Errorf("%+v", calls)
	}
	if status, text, _ := undoOnce(t, call, run.ID); status != http.StatusConflict || !strings.Contains(text, "planUndone") {
		t.Errorf("%d %s", status, text)
	}
}

// An undo of a plan goes on where the client that asked for it is gone, as a phone that went to the background or a page that was
// reloaded is: reading what the uses set takes a while, and an undo that was given up with the request would take nothing back, and
// say nothing.
func TestWebTheUndoOfAPlanGoesOnWhereItsClientIsGone(t *testing.T) {
	var current atomic.Value
	current.Store("22.21.0")
	var holding atomic.Bool
	reading, release, gaveUp := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	var once sync.Once
	runner := testsupport.FixtureRunner().
		OnRun("list", func(options core.ProcessOptions) (core.ProcessOutput, error) {
			if holding.Load() {
				select {
				case reading <- struct{}{}:
				default:
				}
				var done <-chan struct{}
				if options.Context != nil {
					done = options.Context.Done()
				}
				select {
				case <-release:
				case <-done:
					once.Do(func() { close(gaveUp) })
					return core.ProcessOutput{}, options.Context.Err()
				}
			}
			return core.ProcessOutput{Stdout: "All installed sdk versions\n└─┬nodejs\n  ├──24.11.1\n  └──22.21.0\n"}, nil
		}).
		OnDynamic("current", func() core.ProcessOutput {
			return core.ProcessOutput{Stdout: "nodejs -> " + current.Load().(string) + "\n"}
		})
	for _, version := range []string{"24.11.1", "22.21.0"} {
		runner.OnDynamic("use --global nodejs@"+version, func() core.ProcessOutput {
			current.Store(version)
			return core.ProcessOutput{}
		})
	}
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	run := runOfPlan(t, calling(t, server, session), pair.PlanEntryDTO{Sdk: "nodejs", Version: "24.11.1", Scope: "global"})
	waitTaskStatus(t, server, session, fmt.Sprintf(`{"id":%d}`, run.Tasks[0].ID), `"status":"succeeded"`)
	settled(t, model)

	holding.Store(true)
	asking, leave := context.WithCancel(context.Background())
	defer leave()
	left := make(chan struct{})
	go func() {
		defer close(left)
		request, err := http.NewRequestWithContext(asking, http.MethodPost, server.BaseURL()+"/api/plan/undo", strings.NewReader(`{"id":"`+run.ID+`"}`))
		if err != nil {
			return
		}
		request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		request.Header.Set("Content-Type", "application/json")
		if response, err := http.DefaultClient.Do(request); err == nil {
			_ = response.Body.Close()
		}
	}()
	select {
	case <-reading:
	case <-time.After(10 * time.Second):
		t.Fatal("the undo did not read what the use set")
	}
	leave()
	<-left
	// The server hears of a client that left a moment after it did: what gives the reading up then shows within this.
	select {
	case <-gaveUp:
		t.Error("the reading was given up as the client left")
	case <-time.After(time.Second):
	}
	holding.Store(false)
	close(release)
	deadline := time.Now().Add(10 * time.Second)
	for len(runner.Calls("use --global nodejs@22.21.0")) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the use was not taken back after its client left")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The undo of a plan reads what is in effect again before it puts a use back: one that was changed since is left as it is, with the
// reason by its name and in words, and nothing is run.
func TestWebAPlanLeavesAUseThatWasChangedSinceAsItIs(t *testing.T) {
	var current atomic.Value
	current.Store("22.21.0")
	runner := testsupport.FixtureRunner().
		On("list", core.ProcessOutput{Stdout: "All installed sdk versions\n└─┬nodejs\n  ├──24.11.1\n  ├──22.21.0\n  └──20.19.0\n"}).
		OnDynamic("current", func() core.ProcessOutput {
			return core.ProcessOutput{Stdout: "nodejs -> " + current.Load().(string) + "\n"}
		}).
		OnDynamic("use --global nodejs@24.11.1", func() core.ProcessOutput {
			current.Store("24.11.1")
			return core.ProcessOutput{}
		})
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	call := calling(t, server, session)
	run := runOfPlan(t, call, pair.PlanEntryDTO{Sdk: "nodejs", Version: "24.11.1", Scope: "global"})
	if len(run.Tasks) != 1 {
		t.Fatalf("%+v", run.Tasks)
	}
	waitTaskStatus(t, server, session, fmt.Sprintf(`{"id":%d}`, run.Tasks[0].ID), `"status":"succeeded"`)
	settled(t, model)
	current.Store("20.19.0")
	undo := undoUntil(t, call, run.ID)
	if len(undo.Tasks) != 0 || !slices.Equal(undo.Undone, []int{run.Tasks[0].ID}) || len(undo.Skipped) != 1 {
		t.Fatalf("%+v", undo)
	}
	if skip := undo.Skipped[0]; skip.Reason != "changed" || skip.Message != "it was changed since" || skip.Line != "vfox use --global nodejs@24.11.1" {
		t.Errorf("%+v", skip)
	}
	if calls := runner.Calls("use --global nodejs@22.21.0"); len(calls) != 0 {
		t.Errorf("what came after the plan is written over: %+v", calls)
	}
}
