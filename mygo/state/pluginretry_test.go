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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/fakemachine"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// movingVfox plays a vfox that fails the first attempts of `add --source`, and
// that takes a copy that the application made away with it, so that a retry has
// to make it again; a file of the person stays where it is. It notes the file
// that each attempt found.
type movingVfox struct {
	*testsupport.FakeProcessRunner
	mu       sync.Mutex
	failures int
	found    []string
	// release, when set, holds the attempts until it is closed.
	release chan struct{}
}

func (r *movingVfox) Start(executable string, args []string, options core.ProcessOptions, listener core.ProcessListener) (core.RunningProcess, error) {
	if len(args) < 3 || args[0] != "add" || args[1] != "--source" {
		return r.FakeProcessRunner.Start(executable, args, options, listener)
	}
	content, err := os.ReadFile(args[2]) //nolint:gosec // The file of the test, or the copy of the application.
	if err == nil && strings.Contains(args[2], core.TemporaryPrefix) {
		_ = os.Remove(args[2])
	}
	r.mu.Lock()
	r.found = append(r.found, string(content))
	failing := r.failures > 0
	if failing {
		r.failures--
	}
	release := r.release
	r.mu.Unlock()
	output := core.ProcessOutput{}
	switch {
	case err != nil:
		output = core.ProcessOutput{ExitCode: 1, Stderr: "rename " + args[2] + ": no such file or directory\n"}
	case failing:
		output = core.ProcessOutput{ExitCode: 1, Stderr: "temporary network problem\n"}
	}
	if release == nil {
		process := testsupport.CompletedProcess(output)
		process.Attach(listener)
		return process, nil
	}
	process := testsupport.NewFakeRunningProcess()
	process.Attach(listener)
	go func() {
		<-release
		process.WriteStderr(output.Stderr)
		process.Exit(output.ExitCode)
	}()
	return process, nil
}

// hold makes the attempts from now on wait until the result is closed.
func (r *movingVfox) hold() func() {
	release := make(chan struct{})
	r.mu.Lock()
	r.release = release
	r.mu.Unlock()
	return func() { close(release) }
}

func (r *movingVfox) attempts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.found...)
}

func movingModel(t *testing.T, failures int) (*state.EnvModel, *movingVfox, string) {
	t.Helper()
	runner := &movingVfox{FakeProcessRunner: testsupport.FixtureRunner(), failures: failures}
	home := t.TempDir()
	workspace := state.NewWorkspace(state.WorkspaceOptions{
		Runner:        runner,
		SettingsStore: settings.NewMemorySettingsStore(settings.DefaultSettings()),
		Environment:   map[string]string{"HOME": home},
		Locator:       vfox.NewVfoxLocator(map[string]string{}, func(path string) bool { return path == "/usr/bin/vfox" }),
		FindInstalls:  fakemachine.None,
	})
	t.Cleanup(workspace.Dispose)
	workspace.Start()
	return workspace.Local, runner, home
}

// copies lists what is left of the private copies of plugin files.
func copies(t *testing.T, home string) []string {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(home, ".vfox", "tmp", core.TemporaryPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return left
}

// A failed add of an uploaded plugin is run again with a copy of the file that is
// there, although vfox moved the first one away and the task deleted what was left.
func TestRetryingTheAddOfAnUploadedPluginCopiesTheFileAgain(t *testing.T) {
	model, runner, home := movingModel(t, 1)
	task, err := model.AddPluginUpload("myplugin.lua", []byte("PLUGIN = {name = 'mine'}"), "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first attempt to fail", func() bool { return task.Status() == state.TaskFailed })
	waitFor(t, "its copy to go", func() bool { return len(copies(t, home)) == 0 })
	retried := model.Tasks.Retry(task)
	if retried == task {
		t.Fatal("a retry is a task of its own")
	}
	waitFor(t, "the retry to succeed", func() bool { return retried.Status() == state.TaskSucceeded })
	waitFor(t, "its copy to go", func() bool { return len(copies(t, home)) == 0 })
	if got := runner.attempts(); len(got) != 2 || got[0] != "PLUGIN = {name = 'mine'}" || got[1] != got[0] {
		t.Errorf("the attempts found %q", got)
	}
	if first, second := task.Command.Arguments[2], retried.Command.Arguments[2]; first == second || filepath.Base(first) != "myplugin.lua" || filepath.Base(second) != "myplugin.lua" {
		t.Errorf("the copies %q %q", first, second)
	}
	// And again: the retry of a retry.
	if third := model.Tasks.Retry(retried); third == retried {
		t.Error("a retry of a task that succeeded is a task of its own")
	}
	waitFor(t, "the third attempt", func() bool { return len(runner.attempts()) == 3 })
	if got := runner.attempts(); got[2] != got[0] {
		t.Errorf("the attempts found %q", got)
	}
}

// A retry that is queued or runs stands for a second one, as the identical
// commands do: the file is copied once.
func TestRetryingTwiceAtOnceQueuesTheAddOnce(t *testing.T) {
	model, runner, home := movingModel(t, 1)
	task, err := model.AddPluginUpload("myplugin.lua", []byte("PLUGIN = {}"), "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first attempt to fail", func() bool { return task.Status() == state.TaskFailed })
	release := runner.hold()
	first := model.Tasks.Retry(task)
	waitFor(t, "the retry to run", func() bool { return first.Status() == state.TaskRunning })
	// Whichever task of the add is asked to run again, it is the one that runs.
	if second := model.Tasks.Retry(task); second != first {
		t.Errorf("the retry of %d is queued twice: %d and %d", task.ID, first.ID, second.ID)
	}
	if second := model.Tasks.Retry(first); second != first {
		t.Errorf("the retry of the retry is queued as %d, not %d", second.ID, first.ID)
	}
	release()
	waitFor(t, "the retry to succeed", func() bool { return first.Status() == state.TaskSucceeded })
	waitFor(t, "its copy to go", func() bool { return len(copies(t, home)) == 0 })
	if len(runner.attempts()) != 2 || len(model.Tasks.Tasks()) != 2 {
		t.Errorf("%d attempts, %d tasks", len(runner.attempts()), len(model.Tasks.Tasks()))
	}
}

// A file of the computer is copied again as it is by then.
func TestRetryingTheAddOfALocalPluginCopiesTheFileAgain(t *testing.T) {
	model, runner, home := movingModel(t, 1)
	original := filepath.Join(t.TempDir(), "mine.lua")
	if err := os.WriteFile(original, []byte("PLUGIN = {version = 1}"), 0o600); err != nil {
		t.Fatal(err)
	}
	task, err := model.AddPluginFromSource(original, "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first attempt to fail", func() bool { return task.Status() == state.TaskFailed })
	// The person corrects the file, and tries again.
	if err := os.WriteFile(original, []byte("PLUGIN = {version = 2}"), 0o600); err != nil {
		t.Fatal(err)
	}
	retried := model.Tasks.Retry(task)
	waitFor(t, "the retry to succeed", func() bool { return retried.Status() == state.TaskSucceeded })
	waitFor(t, "the copies to go", func() bool { return len(copies(t, home)) == 0 })
	if got := runner.attempts(); len(got) != 2 || got[0] != "PLUGIN = {version = 1}" || got[1] != "PLUGIN = {version = 2}" {
		t.Errorf("the attempts found %q", got)
	}
	if _, err := os.Stat(original); err != nil {
		t.Error("the original must survive")
	}
}

// Where the file of the computer is gone, vfox says so, as it does for a task that
// is not a retry; into another environment the file is copied by the application,
// which says so at once, in a task of its own that failed.
func TestRetryingTheAddOfAPluginWhoseFileIsGone(t *testing.T) {
	here, runner, _ := movingModel(t, 0)
	original := filepath.Join(t.TempDir(), "mine.lua")
	if err := os.WriteFile(original, []byte("PLUGIN = {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	task, err := here.AddPluginFromSource(original, "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the add", func() bool { return task.Status() == state.TaskSucceeded })
	if err := os.Remove(original); err != nil {
		t.Fatal(err)
	}
	retried := here.Tasks.Retry(task)
	waitFor(t, "the retry to fail", func() bool { return retried.Status() == state.TaskFailed })
	if message, _ := retried.ErrorMessage(); !strings.Contains(message, "no such file or directory") || len(runner.attempts()) != 2 {
		t.Errorf("%q after %d attempts", message, len(runner.attempts()))
	}

	home := t.TempDir()
	container := testsupport.NewFakeEnvironment(box("container:r", true), testsupport.FixtureRunner(), home)
	workspace := containerWorkspace(t, testsupport.FixtureRunner(), nil, container)
	inside := model(t, workspace, "container:r")
	source := filepath.Join(t.TempDir(), "mine.zip")
	if err := os.WriteFile(source, []byte("PK"), 0o600); err != nil {
		t.Fatal(err)
	}
	added, err := inside.AddPluginFromSource(source, "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the add", func() bool { return added.Status() == state.TaskSucceeded })
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	again := inside.Tasks.Retry(added)
	message, failed := again.ErrorMessage()
	if again == added || again.Status() != state.TaskFailed || !failed || !strings.Contains(message, "Cannot copy the plugin file") ||
		!strings.Contains(message, "mine.zip") || again.Environment != "container:r" {
		t.Errorf("%v %q in %q", again.Status(), message, again.Environment)
	}
}

// A file too large to keep cannot be written again, which the retry says.
func TestRetryingTheAddOfAnUploadTooLargeToKeepFailsAtOnce(t *testing.T) {
	model, runner, _ := movingModel(t, 1)
	task, err := model.AddPluginUpload("big.lua", []byte(strings.Repeat("-- a comment\n", 400<<10)), "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first attempt to fail", func() bool { return task.Status() == state.TaskFailed })
	retried := model.Tasks.Retry(task)
	message, failed := retried.ErrorMessage()
	if retried.Status() != state.TaskFailed || !failed || !strings.Contains(message, "too large to keep") || len(runner.attempts()) != 1 {
		t.Errorf("%v %q", retried.Status(), message)
	}
}
