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
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// waitTaken waits for the task to end, as the value that it took is recorded while it runs.
func waitTaken(t *testing.T, task *state.VfoxTask) {
	t.Helper()
	select {
	case <-task.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the task")
	}
}

// A task reads what its command takes away as it runs, after the locks and before vfox starts, so that an Undo can write
// back that value and not what a page showed before a terminal changed it.
func TestATaskRecordsWhatItsCommandTakes(t *testing.T) {
	t.Run("no global version", func(t *testing.T) {
		runner := testsupport.FixtureRunner().
			On("current", core.ProcessOutput{}).
			On("unuse --global maven", core.ProcessOutput{})
		model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
		command, err := model.Cli.Unuse("maven", core.UseScopeGlobal, "")
		if err != nil {
			t.Fatal(err)
		}
		task := model.Tasks.Enqueue(command)
		waitTaken(t, task)
		if got, ready, known := task.Taken(); !ready || !known || got != (state.TakenValue{}) {
			t.Errorf("took %+v (ready %v, known %v), want a known empty value", got, ready, known)
		}
	})
	t.Run("a global version", func(t *testing.T) {
		var started atomic.Bool
		var reads atomic.Int32
		runner := testsupport.FixtureRunner().
			OnRun("current", func(core.ProcessOptions) (core.ProcessOutput, error) {
				if started.Load() {
					return core.ProcessOutput{Stdout: "nodejs -> 24.11.1\n"}, nil
				}
				return core.ProcessOutput{Stdout: "maven -> 30\nnodejs -> 24.11.1\n"}, nil
			}).
			OnRun("unuse --global maven", func(core.ProcessOptions) (core.ProcessOutput, error) {
				started.Store(true)
				return core.ProcessOutput{}, nil
			})
		model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
		model.Tasks.SetTakenReader(func(ctx context.Context, command vfox.VfoxCommand) (state.TakenValue, error) {
			reads.Add(1)
			if calls := runner.Calls("unuse"); len(calls) != 0 {
				t.Errorf("the value was read after vfox started: %v", calls)
			}
			return model.TakenBy(ctx, command)
		})
		command, err := model.Cli.Unuse("maven", core.UseScopeGlobal, "")
		if err != nil {
			t.Fatal(err)
		}
		task := model.Tasks.Enqueue(command)
		waitTaken(t, task)
		if got, ready, known := task.Taken(); !ready || !known || got.Version != "30" {
			t.Errorf("took %+v (ready %v, known %v), want the version that the computer had: 30", got, ready, known)
		}
		if got := reads.Load(); got != 1 {
			t.Errorf("read the computer %d times, want once", got)
		}
	})

	t.Run("an alias", func(t *testing.T) {
		runner := testsupport.FixtureRunner().
			On("alias list maven", core.ProcessOutput{Stdout: "maven@lts -> maven@3.9.16\n"}).
			On("alias unset maven lts", core.ProcessOutput{})
		model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
		command, err := model.Cli.AliasUnset("maven", "lts")
		if err != nil {
			t.Fatal(err)
		}
		task := model.Tasks.Enqueue(command)
		waitTaken(t, task)
		if got, ready, known := task.Taken(); !ready || !known || got.Version != "3.9.16" {
			t.Errorf("took %+v (ready %v, known %v), want the target of the alias: 3.9.16", got, ready, known)
		}
	})

	t.Run("a tool of a project", func(t *testing.T) {
		folder := t.TempDir()
		if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte("[tools]\nmaven = { version = \"21\", unlink = true }\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runner := testsupport.FixtureRunner().On("unuse --project maven", core.ProcessOutput{})
		model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
		command, err := model.Cli.Unuse("maven", core.UseScopeProject, folder)
		if err != nil {
			t.Fatal(err)
		}
		task := model.Tasks.Enqueue(command)
		waitTaken(t, task)
		if got, ready, known := task.Taken(); !ready || !known || got.Version != "21" || !got.Unlink {
			t.Errorf("took %+v (ready %v, known %v), want project version 21 with unlink: true", got, ready, known)
		}
	})

	t.Run("a read that fails", func(t *testing.T) {
		runner := testsupport.FixtureRunner().
			OnRun("current", func(core.ProcessOptions) (core.ProcessOutput, error) {
				return core.ProcessOutput{}, errors.New("vfox cannot be read")
			}).
			On("unuse --global maven", core.ProcessOutput{})
		model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
		command, err := model.Cli.Unuse("maven", core.UseScopeGlobal, "")
		if err != nil {
			t.Fatal(err)
		}
		task := model.Tasks.Enqueue(command)
		waitTaken(t, task)
		if got, ready, known := task.Taken(); !ready || known || got.Version != "" {
			t.Errorf("took %+v (ready %v, known %v) where the computer could not be read", got, ready, known)
		}
	})
}

// A command that takes nothing away adds no read of the computer at all.
func TestATaskReadsNothingForACommandThatTakesNothing(t *testing.T) {
	process := testsupport.NewFakeRunningProcess()
	runner := testsupport.FixtureRunner().OnStart("install --yes maven@30", func() *testsupport.FakeRunningProcess { return process })
	model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
	var reads atomic.Int32
	model.Tasks.SetTakenReader(func(_ context.Context, _ vfox.VfoxCommand) (state.TakenValue, error) {
		reads.Add(1)
		return state.TakenValue{}, nil
	})
	command, err := model.Cli.Install("maven", "30")
	if err != nil {
		t.Fatal(err)
	}
	task := model.Tasks.Enqueue(command)
	process.Exit(0)
	waitTaken(t, task)
	if got := reads.Load(); got != 0 {
		t.Errorf("read the value of a command that takes nothing %d times", got)
	}
}

// A retry runs the read again, for what the computer has by then.
func TestARetryRecordsWhatTheCommandTakesAgain(t *testing.T) {
	var current atomic.Value
	current.Store("maven -> 30\nnodejs -> 24.11.1\n")
	runner := testsupport.FixtureRunner().
		OnDynamic("current", func() core.ProcessOutput { return core.ProcessOutput{Stdout: current.Load().(string)} }).
		On("unuse --global maven", core.ProcessOutput{})
	model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
	command, err := model.Cli.Unuse("maven", core.UseScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	first := model.Tasks.Enqueue(command)
	waitTaken(t, first)
	if got, _, _ := first.Taken(); got.Version != "30" {
		t.Fatalf("the first took %+v", got)
	}
	current.Store("maven -> 31\nnodejs -> 24.11.1\n")
	again := model.Tasks.Retry(first)
	waitTaken(t, again)
	if got, _, _ := again.Taken(); got.Version != "31" {
		t.Errorf("the retry took %+v, want what the computer has now: 31", got)
	}
}

// A task that was cancelled while the value was being read records nothing, and never writes that value back.
func TestACancelledTaskRecordsNothing(t *testing.T) {
	runner := testsupport.FixtureRunner().On("unuse --global maven", core.ProcessOutput{})
	model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
	started := make(chan struct{})
	release := make(chan struct{})
	model.Tasks.SetTakenReader(func(_ context.Context, _ vfox.VfoxCommand) (state.TakenValue, error) {
		close(started)
		<-release
		return state.TakenValue{Version: "30"}, nil
	})
	command, err := model.Cli.Unuse("maven", core.UseScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	task := model.Tasks.Enqueue(command)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the value was not read")
	}
	model.Tasks.Cancel(task)
	close(release)
	waitTaken(t, task)
	if got, _, known := task.Taken(); got.Version != "" || known {
		t.Errorf("a cancelled task took %+v (known %v)", got, known)
	}
}

func TestWaitingForTakenEndsWhenAQueuedTaskIsCancelled(t *testing.T) {
	process := testsupport.NewFakeRunningProcess()
	runner := testsupport.FixtureRunner().OnStart("install --yes maven@30", func() *testsupport.FakeRunningProcess { return process })
	model := modelIn(t, runner, t.TempDir(), state.WorkspaceOptions{})
	install, err := model.Cli.Install("maven", "30")
	if err != nil {
		t.Fatal(err)
	}
	first := model.Tasks.Enqueue(install)
	deadline := time.Now().Add(5 * time.Second)
	for first.Status() != state.TaskRunning && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if first.Status() != state.TaskRunning {
		t.Fatal("the task that holds the lane did not start")
	}
	unuse, err := model.Cli.Unuse("maven", core.UseScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	queued := model.Tasks.Enqueue(unuse)
	if queued.Status() != state.TaskQueued {
		t.Fatalf("the task started before the first finished: %s", queued.Status())
	}
	model.Tasks.Cancel(queued)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !queued.WaitTaken(ctx) {
		t.Fatal("waiting for taken stayed blocked after the queued task was cancelled")
	}
	if _, ready, known := queued.Taken(); !ready || known {
		t.Errorf("the cancelled queued task has takenReady=%v, takenKnown=%v; want ready but unknown", ready, known)
	}
	process.Exit(0)
	waitTaken(t, first)
}
