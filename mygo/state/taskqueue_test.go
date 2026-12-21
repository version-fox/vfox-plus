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
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

func testClient(runner *testsupport.FakeProcessRunner) *vfox.Client {
	config := vfox.DefaultLaunchConfig()
	config.Executable = "vfox"
	return vfox.NewClient(runner, config)
}

// waitFor polls condition until it holds. The state changes on other
// goroutines, so the tests wait for what they assert.
func waitFor(t *testing.T, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// mustCommand unwraps the result of a command builder; the commands of the
// tests are valid, so an error is a bug of the test.
func mustCommand(command vfox.VfoxCommand, err error) vfox.VfoxCommand {
	if err != nil {
		panic(err)
	}
	return command
}

// finishedTasks collects the tasks a queue reports as finished.
type finishedTasks struct {
	mu    sync.Mutex
	tasks []*state.VfoxTask
}

func collectFinished(queue *state.TaskQueue) *finishedTasks {
	collected := &finishedTasks{}
	queue.OnFinished(func(task *state.VfoxTask) {
		collected.mu.Lock()
		defer collected.mu.Unlock()
		collected.tasks = append(collected.tasks, task)
	})
	return collected
}

func (f *finishedTasks) snapshot() []*state.VfoxTask {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*state.VfoxTask(nil), f.tasks...)
}

func (f *finishedTasks) count() int { return len(f.snapshot()) }

func TestRunsOneCommandAtATimeInOrder(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	first := testsupport.NewFakeRunningProcess()
	second := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes nodejs@24", func() *testsupport.FakeRunningProcess { return first })
	runner.OnStart("install --yes java@21", func() *testsupport.FakeRunningProcess { return second })
	a := queue.Enqueue(mustCommand(cli.Install("nodejs", "24")))
	b := queue.Enqueue(mustCommand(cli.Install("java", "21")))
	waitFor(t, "the first process", func() bool { return len(runner.Invocations()) == 1 })
	if a.Status() != state.TaskRunning || b.Status() != state.TaskQueued || queue.ActiveCount() != 2 {
		t.Fatalf("got %v %v %d", a.Status(), b.Status(), queue.ActiveCount())
	}
	first.Exit(0)
	waitFor(t, "a to succeed and b to run", func() bool {
		return a.Status() == state.TaskSucceeded && b.Status() == state.TaskRunning
	})
	waitFor(t, "the second process", func() bool { return len(runner.Invocations()) == 2 })
	second.Exit(0)
	waitFor(t, "both to finish", func() bool { return finished.count() == 2 })
	tasks := queue.Tasks()
	if len(tasks) != 2 || tasks[0] != b || tasks[1] != a {
		t.Errorf("newest first, got %v", tasks)
	}
	if got := finished.snapshot(); got[0] != a || got[1] != b {
		t.Errorf("finished out of order")
	}
	if _, ok := a.StartedAt(); !ok {
		t.Error("started")
	}
	if _, ok := a.FinishedAt(); !ok {
		t.Error("finished")
	}
}

func TestDoesNotQueueAnIdenticalActiveCommandTwice(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	runner.OnStart("update --all", testsupport.NewFakeRunningProcess)
	a := queue.Enqueue(cli.UpdateAllPlugins())
	if b := queue.Enqueue(cli.UpdateAllPlugins()); b != a || len(queue.Tasks()) != 1 {
		t.Error("identical commands must share a task")
	}
}

// The last choice of the person is the one that holds: a command that is queued
// again, after another one on the same plugin, runs after it. Use 20, use 22 and
// use 20 once more must end with 20, and install, uninstall and install with the
// version installed.
func TestAnIdenticalCommandIsQueuedAgainAfterAnotherOneOnThePlugin(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	var mu sync.Mutex
	var started []string
	var processes []*testsupport.FakeRunningProcess
	for _, args := range []string{"install --yes java@21", "uninstall java@21", "use --global nodejs@20.0.0", "use --global nodejs@22.0.0"} {
		runner.OnStart(args, func() *testsupport.FakeRunningProcess {
			process := testsupport.NewFakeRunningProcess()
			mu.Lock()
			defer mu.Unlock()
			started, processes = append(started, args), append(processes, process)
			return process
		})
	}
	use := func(version string) *state.VfoxTask {
		return queue.Enqueue(mustCommand(cli.Use("nodejs", version, core.UseScopeGlobal, "")))
	}
	java := queue.Enqueue(mustCommand(cli.Install("java", "21")))
	first, second := use("20.0.0"), use("22.0.0")
	if third := use("20.0.0"); third == first || third.Status() != state.TaskQueued {
		t.Fatalf("use 20 after use 22 shares the task of the first one")
	}
	// What is queued again after the last of its plugin is that one.
	again := use("20.0.0")
	if again == first || again == second || len(queue.Tasks()) != 4 || use("20.0.0") != again {
		t.Errorf("%d tasks", len(queue.Tasks()))
	}
	// Another plugin in between changes nothing: the last that touches nodejs is use 20.
	queue.Enqueue(mustCommand(cli.Install("maven", "3.9.16")))
	if use("20.0.0") != again || len(queue.Tasks()) != 5 {
		t.Errorf("%d tasks", len(queue.Tasks()))
	}
	// A command on the same plugin that came before it is the last one to stand on.
	uninstall := queue.Enqueue(mustCommand(cli.Uninstall("java", "21")))
	reinstall := queue.Enqueue(mustCommand(cli.Install("java", "21")))
	if reinstall == java || uninstall == java || len(queue.Tasks()) != 7 || queue.Enqueue(mustCommand(cli.Install("java", "21"))) != reinstall {
		t.Errorf("%d tasks", len(queue.Tasks()))
	}
	// Each runs in the order that it was queued in, which the last of them ends.
	for done := 0; done < 5; done++ {
		waitFor(t, "the next process", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(processes) > done
		})
		mu.Lock()
		process := processes[done]
		mu.Unlock()
		process.Exit(0)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{"install --yes java@21", "use --global nodejs@20.0.0", "use --global nodejs@22.0.0", "use --global nodejs@20.0.0", "uninstall java@21"}
	if len(started) < len(want) || !slices.Equal(started[:len(want)], want) {
		t.Errorf("the commands ran as %q, want %q first", started, want)
	}
}

func TestTurnsProgressBarsIntoProgressAndKeepsABoundedLog(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	task := queue.Enqueue(mustCommand(cli.Install("maven", "3.9.16")))
	var notified int
	var mu sync.Mutex
	task.AddListener(func() {
		mu.Lock()
		defer mu.Unlock()
		notified++
	})
	process.WriteStdout("Preinstalling maven@3.9.16...\n")
	process.WriteStderr("\rDownloading...  42% [===>  ] (1 MB/s)\r")
	waitFor(t, "progress", func() bool {
		progress, ok := task.Progress()
		return ok && progress == 0.42
	})
	if got := task.Log(); len(got) != 1 || got[0] != "Preinstalling maven@3.9.16..." {
		t.Fatalf("got %q", got)
	}
	process.WriteStdout("one\ntwo\nthree")
	process.Exit(0)
	waitFor(t, "success", func() bool { return task.Status() == state.TaskSucceeded })
	got := task.Log()
	if last, ok := task.LastLine(); len(got) != 3 || got[0] != "one" || got[2] != "three" ||
		!ok || last != "three" || task.DroppedLines() != 1 {
		t.Errorf("got %q %d", got, task.DroppedLines())
	}
	if code, ok := task.ExitCode(); !ok || code != 0 {
		t.Errorf("got %d %v", code, ok)
	}
	mu.Lock()
	defer mu.Unlock()
	if notified == 0 {
		t.Error("expected notifications")
	}
}

// The stage of an installation follows what vfox says, and its progress bar on standard error and its words on
// standard output, which can come out of order, do not take it back. Each further package of an installation begins
// with a look-up.
func TestTheStageOfAnInstallationDoesNotGoBack(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 0, 0)
	defer queue.Dispose()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes java@21", func() *testsupport.FakeRunningProcess { return process })
	task := queue.Enqueue(mustCommand(cli.Install("java", "21")))
	// bar and says hand the task a line of the progress bar, or lines of words, and check its stage once it took them.
	bar := func(line string, progress float64, want vfox.InstallStage) {
		t.Helper()
		process.WriteStderr("\r" + line + "\r")
		waitFor(t, line, func() bool { got, _ := task.Progress(); return got == progress })
		if got := task.Stage(); got != want {
			t.Errorf("after %q: stage %q, want %q", line, got, want)
		}
	}
	says := func(want vfox.InstallStage, lines ...string) {
		t.Helper()
		process.WriteStdout(strings.Join(lines, "\n") + "\n")
		last := lines[len(lines)-1]
		waitFor(t, last, func() bool { got, _ := task.LastLine(); return got == last })
		if got := task.Stage(); got != want {
			t.Errorf("after %q: stage %q, want %q", last, got, want)
		}
	}
	bar("Downloading...   1% [      ]", 0.01, vfox.StageDownloading)
	says(vfox.StageDownloading, "Preinstalling java@21...")
	bar("Downloading...  42% [===>  ]", 0.42, vfox.StageDownloading)
	says(vfox.StageVerifying, "Verifying checksum 00aa...")
	bar("Downloading... 100% [======]", 1, vfox.StageVerifying)
	says(vfox.StageUnpacking, "Unpacking /tmp/jdk.tar.gz...")
	says(vfox.StageResolving, "Preinstalling fx@21...")
	bar("Downloading...   7% [      ]", 0.07, vfox.StageDownloading)
	says(vfox.StageInstalled, "Verifying checksum 11bb...", "Unpacking /tmp/fx.zip...", "Install java@21 success!")
	bar("Downloading... 100% [======]", 1, vfox.StageInstalled)
	process.Exit(0)
	waitFor(t, "the end", func() bool { return task.Status() == state.TaskSucceeded })
	if task.Stage() != vfox.StageInstalled {
		t.Errorf("stage %q", task.Stage())
	}
}

func TestTrimsFinishedTaskLogsToTheKeptTail(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 0, 0)
	queue.KeptLogLines = 5
	defer queue.Dispose()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	task := queue.Enqueue(mustCommand(cli.Install("maven", "3.9.16")))
	waitFor(t, "running", func() bool { return task.Status() == state.TaskRunning })
	process.WriteStdout("l0\nl1\nl2\nl3\nl4\nl5\nl6\n")
	waitFor(t, "streamed lines", func() bool { return len(task.Log()) == 7 })
	if got := task.Log(); len(got) != 7 || got[0] != "l0" {
		t.Fatalf("running tasks keep everything, got %q", got)
	}
	process.Exit(0)
	waitFor(t, "success", func() bool { return task.Status() == state.TaskSucceeded })
	if got := task.Log(); len(got) != 5 || got[0] != "l2" || got[4] != "l6" {
		t.Errorf("want the newest 5 lines, got %q", got)
	}
	if task.DroppedLines() != 2 {
		t.Errorf("want 2 dropped lines, got %d", task.DroppedLines())
	}
}

func TestSummarisesFailures(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	runner.On("install --yes maven@3.9.16", testsupport.FixtureOutput("install-failure", 1))
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	task := queue.Enqueue(mustCommand(cli.Install("maven", "3.9.16")))
	waitFor(t, "failure", func() bool { return finished.count() == 1 })
	if task.Status() != state.TaskFailed {
		t.Fatalf("got %v", task.Status())
	}
	// vfox 1.1.0 prints the reason on standard output and the generic
	// "failed to install maven" on standard error.
	message, _ := task.ErrorMessage()
	want := "mark installation in progress: open /tmp/vfox-sb/home/.vfox/cache/maven/.v-3.9.16.installing: permission denied"
	if message != want {
		t.Errorf("got %q", message)
	}
}

// An install by name fails in the hook of the plugin, and vfox prints the sentence of
// the plugin with a Lua traceback below it. The task keeps its lines without their
// indentation, and the summary is still the sentence, not the end of the traceback.
func TestSummarisesTheErrorOfAPluginWithoutItsTraceback(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	runner.On("install --yes java@99-tem", testsupport.FixtureOutput("install-plugin-error", 1))
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	task := queue.Enqueue(mustCommand(cli.Install("java", "99-tem")))
	waitFor(t, "failure", func() bool { return finished.count() == 1 })
	message, _ := task.ErrorMessage()
	want := "No JDK found for 99-tem on linux/amd64. Please check available versions with 'vfox search java'"
	if task.Status() != state.TaskFailed || message != want {
		t.Errorf("got %v %q", task.Status(), message)
	}
}

func TestReportsExitCodeAndMissingExecutables(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	runner.On("update java", core.ProcessOutput{ExitCode: 4})
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	task := queue.Enqueue(mustCommand(cli.UpdatePlugin("java")))
	waitFor(t, "failure", func() bool { return finished.count() == 1 })
	if message, _ := task.ErrorMessage(); message != "vfox exited with code 4" || task.Status() != state.TaskFailed {
		t.Errorf("got %q", message)
	}
	missing := testsupport.NewFakeProcessRunner()
	missing.SetMissingExecutable(true)
	missingQueue := state.NewTaskQueue(testClient(missing), 3, 2)
	defer missingQueue.Dispose()
	missingFinished := collectFinished(missingQueue)
	failed := missingQueue.Enqueue(mustCommand(cli.UpdatePlugin("java")))
	waitFor(t, "failure", func() bool { return missingFinished.count() == 1 })
	if message, ok := failed.ErrorMessage(); !ok || message != "No such file or directory" || failed.Status() != state.TaskFailed {
		t.Errorf("got %q %v", message, ok)
	}
	if _, ok := failed.ExitCode(); ok {
		t.Error("a process that never ran has no exit code")
	}
}

func TestCancelsQueuedTasksWithoutRunningThem(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("update --all", func() *testsupport.FakeRunningProcess { return process })
	running := queue.Enqueue(cli.UpdateAllPlugins())
	queued := queue.Enqueue(mustCommand(cli.UpdatePlugin("java")))
	queue.Cancel(queued)
	if queued.Status() != state.TaskCancelled || finished.count() != 1 || finished.snapshot()[0] != queued {
		t.Fatalf("got %v %d", queued.Status(), finished.count())
	}
	if _, ok := queued.StartedAt(); ok {
		t.Error("a cancelled queued task never started")
	}
	process.Exit(0)
	waitFor(t, "the running task", func() bool { return running.Status() == state.TaskSucceeded })
	if len(runner.Calls("update java")) != 0 {
		t.Error("a cancelled queued task must not run")
	}
}

func TestKillsCancelledRunningTasks(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes go@1", func() *testsupport.FakeRunningProcess { return process })
	task := queue.Enqueue(mustCommand(cli.Install("go", "1")))
	waitFor(t, "the process", func() bool { return len(runner.Invocations()) == 1 })
	queue.Cancel(task)
	if task.Status() != state.TaskCancelled {
		t.Fatalf("got %v", task.Status())
	}
	waitFor(t, "the process to be killed", process.IsKilled)
	waitFor(t, "the task to be announced", func() bool { return finished.count() == 1 })
	if message, ok := task.ErrorMessage(); ok {
		t.Errorf("a cancelled task did not fail: %q", message)
	}
	queue.Cancel(task)
	if task.Status() != state.TaskCancelled || finished.count() != 1 {
		t.Error("a finished task is not cancelled again")
	}
}

// A task cancelled as soon as it is queued either has not started its process yet, and
// never does, or has, and the process is killed.
func TestKillsTasksCancelledWhileStarting(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes go@1", func() *testsupport.FakeRunningProcess { return process })
	task := queue.Enqueue(mustCommand(cli.Install("go", "1")))
	queue.Cancel(task)
	waitFor(t, "the task to be announced", func() bool { return finished.count() == 1 })
	if len(runner.Invocations()) == 1 && !process.IsKilled() {
		t.Error("the process that was started must be killed")
	}
	if task.Status() != state.TaskCancelled {
		t.Errorf("got %v", task.Status())
	}
}

// A task that is cancelled the moment it is running, before its goroutine has begun,
// never starts its command, with a lock or without one. The queue tells its listeners
// of the task that it has set running before the goroutine starts, and one cancels it
// there.
func TestACancelledTaskNeverStartsItsCommand(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	queue.AddListener(func() {
		for _, task := range queue.Tasks() {
			if task.Status() == state.TaskRunning {
				queue.Cancel(task)
			}
		}
	})

	for _, lockPath := range []string{"", filepath.Join(t.TempDir(), "tasks.lock")} {
		queue.LockPath = lockPath
		before := finished.count()
		task := queue.Enqueue(mustCommand(cli.Install("go", fmt.Sprint(before))))
		waitFor(t, "the task to be announced", func() bool { return finished.count() == before+1 })
		if task.Status() != state.TaskCancelled {
			t.Errorf("with the lock %q the task is %v", lockPath, task.Status())
		}
		if _, ok := task.StartedAt(); ok {
			t.Errorf("with the lock %q the cancelled task has a start", lockPath)
		}
	}
	if got := runner.Invocations(); len(got) != 0 {
		t.Errorf("the command of a cancelled task started: %v", got)
	}
}

// A task cancelled while its process is being started, which takes a while in an
// environment other than the computer, has the process killed as soon as it is there.
func TestKillsTasksCancelledWhileTheirProcessIsBeingStarted(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	process := testsupport.NewFakeRunningProcess()
	starting, proceed := make(chan struct{}), make(chan struct{})
	runner.OnStart("install --yes go@1", func() *testsupport.FakeRunningProcess {
		close(starting)
		<-proceed
		return process
	})
	task := queue.Enqueue(mustCommand(cli.Install("go", "1")))
	select {
	case <-starting:
	case <-time.After(5 * time.Second):
		t.Fatal("the process is not started")
	}
	queue.Cancel(task)
	if task.Status() != state.TaskCancelled {
		t.Fatalf("got %v", task.Status())
	}
	close(proceed)
	waitFor(t, "the task to be announced", func() bool { return finished.count() == 1 })
	if !process.IsKilled() {
		t.Error("the process must be killed")
	}
}

// queueLane is where a task is queued and cancelled: the queue, for the computer, or the
// view of another environment.
type queueLane interface {
	Enqueue(command vfox.VfoxCommand) *state.VfoxTask
	Cancel(task *state.VfoxTask)
}

// holdTheLock takes the lock at path as another process of the machine does, a second
// vfox+ say, and keeps it until release is called or the test ends.
func holdTheLock(t *testing.T, path string) (release func()) {
	t.Helper()
	other := core.NewProcessLock(path)
	if err := other.Lock(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(other.Unlock)
	return other.Unlock
}

// Another process holds the lock of the tasks. The task that waits for it shows as running,
// and cancelling it ends the wait at once, with the lock still held: its command never
// starts, not even when the lock is released afterwards, and the next task of the
// environment takes its place in the wait instead of staying behind it (#193).
func TestCancellingATaskThatWaitsForTheLockEndsItAndLetsTheNextOneWait(t *testing.T) {
	lanes := []struct {
		name string
		lane func(queue *state.TaskQueue, cli *vfox.Client, lockPath string) queueLane
	}{
		{"the computer", func(queue *state.TaskQueue, _ *vfox.Client, lockPath string) queueLane {
			queue.LockPath = lockPath
			return queue
		}},
		{"another environment", func(queue *state.TaskQueue, cli *vfox.Client, lockPath string) queueLane {
			return queue.View("container:x", cli, lockPath)
		}},
	}
	for _, c := range lanes {
		t.Run(c.name, func(t *testing.T) {
			runner := testsupport.NewFakeProcessRunner()
			cli := testClient(runner)
			queue := state.NewTaskQueue(cli, 3, 2)
			t.Cleanup(queue.Dispose)
			finished := collectFinished(queue)
			path := filepath.Join(t.TempDir(), "tasks.lock")
			lane := c.lane(queue, cli, path)
			release := holdTheLock(t, path)

			a := lane.Enqueue(mustCommand(cli.Install("nodejs", "24")))
			b := lane.Enqueue(mustCommand(cli.Install("java", "21")))
			if a.Status() != state.TaskRunning || b.Status() != state.TaskQueued {
				t.Fatalf("a is %v and b is %v", a.Status(), b.Status())
			}
			// Time for a to reach the lock, which it waits for.
			time.Sleep(150 * time.Millisecond)

			lane.Cancel(a)
			if a.Status() != state.TaskCancelled {
				t.Fatalf("a is %v after it was cancelled", a.Status())
			}
			// The other process still holds the lock, and the task ends all the same. The
			// bound only tells that it does from that it never does.
			select {
			case <-a.Done():
			case <-time.After(5 * time.Second):
				t.Fatal("the cancelled task does not end while it waits for the lock")
			}
			if got := finished.snapshot(); len(got) != 1 || got[0] != a {
				t.Errorf("the tasks that finished are %v, want the cancelled one", got)
			}
			if message, ok := a.ErrorMessage(); ok {
				t.Errorf("a cancelled task did not fail: %q", message)
			}
			if _, ok := a.ExitCode(); ok {
				t.Error("a command that never ran has no exit code")
			}
			if _, ok := a.StartedAt(); ok {
				t.Error("a command that never ran has no start")
			}
			if _, ok := a.FinishedAt(); !ok {
				t.Error("a cancelled task has finished")
			}

			// b is not stuck behind a: it is the one that waits for the lock now.
			waitFor(t, "b to take the place of a", func() bool { return b.Status() == state.TaskRunning })
			if got := runner.Invocations(); len(got) != 0 {
				t.Fatalf("a command started while the other process holds the lock: %v", got)
			}

			release()
			waitFor(t, "b to run once the lock is free", func() bool { return b.Status() == state.TaskSucceeded })
			if got := runner.Calls("install --yes nodejs@24"); len(got) != 0 {
				t.Errorf("the command of the cancelled task ran after the lock was released: %v", got)
			}
			if got := runner.Calls("install --yes java@21"); len(got) != 1 {
				t.Errorf("the command of b ran %d times", len(got))
			}
			if a.Status() != state.TaskCancelled {
				t.Errorf("a is %v at the end", a.Status())
			}
		})
	}
}

// A lock that cannot be taken at all, because a file is where its folder should be, fails
// the task, whose command does not run without it: that is not a cancellation.
func TestATaskFailsWhenItsLockCannotBeTaken(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	queue.LockPath = filepath.Join(blocker, "tasks.lock")

	task := queue.Enqueue(mustCommand(cli.Install("go", "1")))
	waitFor(t, "the task to end", func() bool { return finished.count() == 1 })
	if message, ok := task.ErrorMessage(); task.Status() != state.TaskFailed || !ok || message == "" {
		t.Errorf("the task is %v, with the message %q", task.Status(), message)
	}
	if got := runner.Invocations(); len(got) != 0 {
		t.Errorf("the command ran without the lock: %v", got)
	}
}

// Disposing of the queue does not wait for a task that waits for the lock, which another
// process may hold for as long as it likes, for the ten seconds that it gives a process.
func TestDisposeDoesNotWaitForATaskThatWaitsForTheLock(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	queue.LockPath = filepath.Join(t.TempDir(), "tasks.lock")
	t.Cleanup(queue.Dispose)
	release := holdTheLock(t, queue.LockPath)
	waiting := queue.Enqueue(mustCommand(cli.Install("nodejs", "24")))
	queue.Enqueue(mustCommand(cli.Install("java", "21")))
	// Time for the first task to reach the lock, which it waits for.
	time.Sleep(150 * time.Millisecond)

	disposed := make(chan struct{})
	go func() {
		queue.Dispose()
		close(disposed)
	}()
	select {
	case <-disposed:
	case <-time.After(5 * time.Second):
		t.Fatal("Dispose waits for a task that waits for the lock")
	}
	select {
	case <-waiting.Done():
	default:
		t.Error("the task that waited for the lock has not ended")
	}
	if waiting.Status() != state.TaskCancelled {
		t.Errorf("the task that waited for the lock is %v", waiting.Status())
	}
	// Nothing starts once the lock is free, either.
	release()
	time.Sleep(200 * time.Millisecond)
	if got := runner.Invocations(); len(got) != 0 {
		t.Errorf("a disposed queue started %v", got)
	}
}

func TestRetriesAndClearsFinishedTasks(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	runner.On("update java", core.ProcessOutput{ExitCode: 1, Stdout: "java plugin not installed\n"})
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	failed := queue.Enqueue(mustCommand(cli.UpdatePlugin("java")))
	waitFor(t, "failure", func() bool { return finished.count() == 1 })
	if message, _ := failed.ErrorMessage(); failed.Status() != state.TaskFailed || message != "java plugin not installed" {
		t.Fatalf("got %v %q", failed.Status(), message)
	}
	runner.On("update java", testsupport.FixtureOutput("update", 0))
	retried := queue.Retry(failed)
	waitFor(t, "success", func() bool { return finished.count() == 2 })
	if retried == failed || retried.Status() != state.TaskSucceeded || !queue.HasFinished() {
		t.Error("a retry is a new task")
	}
	queue.ClearFinished()
	if len(queue.Tasks()) != 0 || queue.HasFinished() {
		t.Error("expected no tasks")
	}
}

func TestForgetsTheOldestFinishedTasks(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	for i, name := range []string{"a", "b", "c", "d"} {
		queue.Enqueue(mustCommand(cli.UpdatePlugin(name)))
		waitFor(t, name, func() bool { return finished.count() == i+1 })
	}
	var names []string
	for _, task := range queue.Tasks() {
		names = append(names, task.Command.Sdk)
	}
	if len(names) != 3 || names[0] != "d" || names[1] != "c" || names[2] != "b" {
		t.Errorf("got %q", names)
	}
}

func TestFindsTheActiveTask(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	runner.OnStart("install --yes go@1", testsupport.NewFakeRunningProcess)
	task := queue.Enqueue(mustCommand(cli.Install("go", "1")))
	if found := queue.ActiveTask(vfox.OperationInstall, "go", "1"); found != task {
		t.Error("expected the task")
	}
	if found := queue.ActiveTask(vfox.OperationUninstall, "go", ""); found != nil {
		t.Error("expected nothing")
	}
	if found := queue.ActiveTask("", "java", ""); found != nil {
		t.Error("expected nothing")
	}
	if found := queue.ActiveTask("", "", "2"); found != nil {
		t.Error("expected nothing")
	}
	if found := queue.ActiveTask("", "", ""); found != task {
		t.Error("expected the task")
	}
}

func TestDisposeKillsRunningProcesses(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes go@1", func() *testsupport.FakeRunningProcess { return process })
	queue := state.NewTaskQueue(cli, 3, 2)
	queue.Enqueue(mustCommand(cli.Install("go", "1")))
	// Disposed while the process is being started, it ends up killed.
	queue.Dispose()
	waitFor(t, "the process", func() bool { return len(runner.Invocations()) == 1 })
	waitFor(t, "the process to be killed", process.IsKilled)
	queue.Dispose()
	if !queue.IsDisposed() {
		t.Error("expected the queue to be disposed")
	}
}

func TestDisposeKillsStartedProcesses(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes go@1", func() *testsupport.FakeRunningProcess { return process })
	queue := state.NewTaskQueue(cli, 3, 2)
	queue.Enqueue(mustCommand(cli.Install("go", "1")))
	waitFor(t, "the process", func() bool { return len(runner.Invocations()) == 1 })
	queue.Dispose()
	waitFor(t, "the process to be killed", process.IsKilled)
	// A disposed queue starts nothing.
	queue.Enqueue(mustCommand(cli.Install("go", "2")))
	time.Sleep(20 * time.Millisecond)
	if len(runner.Invocations()) != 1 {
		t.Errorf("got %d invocations", len(runner.Invocations()))
	}
}

func TestFinalizerRunsWhenTheTaskFinishes(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	// An unmatched streamed command completes immediately.
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	finished := collectFinished(queue)
	var mu sync.Mutex
	calls := 0
	task := queue.EnqueueWithFinalizer(mustCommand(cli.Install("go", "1")), func() {
		mu.Lock()
		defer mu.Unlock()
		calls++
	})
	waitFor(t, "the task to finish", func() bool { return finished.count() == 1 })
	if task.Status() != state.TaskSucceeded {
		t.Fatalf("got %v", task.Status())
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Errorf("the finalizer ran %d times, want once", calls)
	}
}

func TestFinalizerRunsImmediatelyWhenTheCommandIsDeduplicated(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	runner.OnStart("update --all", testsupport.NewFakeRunningProcess)
	queue := state.NewTaskQueue(cli, 3, 2)
	defer queue.Dispose()
	first := queue.Enqueue(cli.UpdateAllPlugins())
	var mu sync.Mutex
	calls := 0
	second := queue.EnqueueWithFinalizer(cli.UpdateAllPlugins(), func() {
		mu.Lock()
		defer mu.Unlock()
		calls++
	})
	if second != first {
		t.Error("an identical active command must share its task")
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Errorf("the orphaned finalizer ran %d times, want once", calls)
	}
}

func TestFinalizerRunsForQueuedTasksOnDispose(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	runner.OnStart("update --all", testsupport.NewFakeRunningProcess)
	queue := state.NewTaskQueue(cli, 3, 2)
	queue.Enqueue(cli.UpdateAllPlugins())
	var mu sync.Mutex
	calls := 0
	queued := queue.EnqueueWithFinalizer(mustCommand(cli.Install("go", "1")), func() {
		mu.Lock()
		defer mu.Unlock()
		calls++
	})
	if queued.Status() != state.TaskQueued {
		t.Fatalf("got %v", queued.Status())
	}
	queue.Dispose()
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Errorf("the queued finalizer ran %d times, want once", calls)
	}
}

// Cancelling a task that waits does not wait for its finalizer, which may take a
// while in another environment; disposing of the queue does.
func TestCancellingDoesNotWaitForTheFinalizer(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	runner.OnStart("update --all", testsupport.NewFakeRunningProcess)
	queue := state.NewTaskQueue(cli, 3, 2)
	queue.Enqueue(cli.UpdateAllPlugins())
	release := make(chan struct{})
	var ran atomic.Bool
	queued := queue.EnqueueWithFinalizer(mustCommand(cli.Install("go", "1")), func() {
		<-release
		ran.Store(true)
	})
	cancelled := make(chan struct{})
	go func() {
		queue.Cancel(queued)
		close(cancelled)
	}()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelling waits for the finalizer")
	}
	if queued.Status() != state.TaskCancelled || ran.Load() {
		t.Fatalf("%v %v", queued.Status(), ran.Load())
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(release)
	}()
	queue.Dispose()
	if !ran.Load() {
		t.Error("disposing of the queue did not wait for the finalizer")
	}
}

func TestFailedTasksKeepTheirFullLogOnDisk(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 0, 0)
	queue.KeptLogLines = 5
	queue.TaskLogDir = t.TempDir()
	defer queue.Dispose()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	task := queue.Enqueue(mustCommand(cli.Install("maven", "3.9.16")))
	waitFor(t, "running", func() bool { return task.Status() == state.TaskRunning })
	var out strings.Builder
	for i := 0; i < 7; i++ {
		fmt.Fprintf(&out, "l%d\n", i)
	}
	process.WriteStdout(out.String())
	process.Exit(1)
	waitFor(t, "failure", func() bool { return task.Status() == state.TaskFailed })
	if got := task.Log(); len(got) != 5 || got[0] != "l2" {
		t.Fatalf("want the newest 5 lines in memory, got %q", got)
	}
	if task.DroppedLines() != 2 {
		t.Fatalf("want 2 dropped lines, got %d", task.DroppedLines())
	}
	path, ok := task.LogFile()
	if !ok {
		t.Fatal("want the full log kept for a failed task")
	}
	content, err := os.ReadFile(path) //nolint:gosec // The path comes from LogFile.
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 7; i++ {
		if !strings.Contains(string(content), fmt.Sprintf("l%d\n", i)) {
			t.Fatalf("the full log misses l%d:\n%s", i, content)
		}
	}
}

// Forgetting the finished tasks deletes the full logs that the failed ones kept, as
// forgetting one of them does when the queue trims them.
func TestClearingTheFinishedTasksDeletesTheirLogFiles(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 0, 0)
	dir := t.TempDir()
	queue.TaskLogDir = dir
	dispose := sync.OnceFunc(queue.Dispose)
	defer dispose()
	fail := func(version string) *state.VfoxTask {
		process := testsupport.NewFakeRunningProcess()
		runner.OnStart("install --yes maven@"+version, func() *testsupport.FakeRunningProcess { return process })
		task := queue.Enqueue(mustCommand(cli.Install("maven", version)))
		waitFor(t, "running", func() bool { return task.Status() == state.TaskRunning })
		process.WriteStdout("boom\n")
		process.Exit(1)
		waitFor(t, "failure", func() bool { return task.Status() == state.TaskFailed })
		return task
	}
	first, second := fail("9.1"), fail("9.2")
	for _, task := range []*state.VfoxTask{first, second} {
		if path, ok := task.LogFile(); !ok {
			t.Fatal("a failed task keeps its log")
		} else if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	// A task that waits has no log yet, and stays.
	busy := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@9.3", func() *testsupport.FakeRunningProcess { return busy })
	running := queue.Enqueue(mustCommand(cli.Install("maven", "9.3")))
	waitFor(t, "running", func() bool { return running.Status() == state.TaskRunning })
	busy.WriteStdout("working\n")
	queue.ClearFinished()
	if len(queue.Tasks()) != 1 {
		t.Fatalf("%d tasks are left", len(queue.Tasks()))
	}
	// What a clearing took is kept, with its logs, so that it can be taken back.
	waitFor(t, "the logs", func() bool { return len(logFiles(t, dir)) == 3 })
	if got := queue.RestoreCleared(); got != 2 || len(queue.Tasks()) != 3 || queue.Tasks()[2] != first || queue.Tasks()[1] != second {
		t.Fatalf("restored %d: %v", got, queue.Tasks())
	}
	if _, ok := first.LogFile(); !ok {
		t.Error("a restored task lost its log")
	}
	if got := queue.RestoreCleared(); got != 0 {
		t.Errorf("restored %d twice", got)
	}
	queue.ClearFinished()
	busy.Exit(1)
	waitFor(t, "failure", func() bool { return running.Status() == state.TaskFailed })
	// The tasks of one environment alone: the others keep theirs.
	view := queue.View("container:x", cli, "")
	other := view.Enqueue(mustCommand(cli.Install("maven", "9.4")))
	waitFor(t, "the other one", func() bool { return !other.Status().IsActive() })
	if len(logFiles(t, dir)) != 3 {
		t.Fatalf("the logs are %v", logFiles(t, dir))
	}
	// A clearing of one environment lets go of its own tasks alone: what the computer cleared stays restorable,
	// with its logs, until a clearing of the computer.
	view.ClearFinished()
	if len(queue.Tasks()) != 1 || len(logFiles(t, dir)) != 3 {
		t.Errorf("clearing another environment forgot a task of the computer or deleted its log: %d tasks, %v", len(queue.Tasks()), logFiles(t, dir))
	}
	// The clearing of the computer lets go of what the one before took.
	queue.ClearFinished()
	if files := logFiles(t, dir); len(files) != 1 {
		t.Errorf("a cleared task keeps its log until the next clearing: %v", files)
	}
	dispose()
	if files := logFiles(t, dir); len(files) != 0 {
		t.Errorf("the logs of cleared tasks are left: %v", files)
	}
}

// logFiles lists the files of the logs in dir.
func logFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		// The lock beside a log is not a log.
		if strings.HasSuffix(entry.Name(), ".log") {
			names = append(names, entry.Name())
		}
	}
	return names
}

func TestSuccessfulTasksDeleteTheirSpilledLog(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 0, 0)
	dir := t.TempDir()
	queue.TaskLogDir = dir
	defer queue.Dispose()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@3.9.16", func() *testsupport.FakeRunningProcess { return process })
	task := queue.Enqueue(mustCommand(cli.Install("maven", "3.9.16")))
	waitFor(t, "running", func() bool { return task.Status() == state.TaskRunning })
	process.WriteStdout("ok\n")
	process.Exit(0)
	waitFor(t, "success", func() bool { return task.Status() == state.TaskSucceeded })
	if _, ok := task.LogFile(); ok {
		t.Error("successful tasks keep no log file")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("want the log deleted, got %v", entries)
	}
}

func TestFailedTaskLogsArePrunedToTheNewest(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 0, 0)
	dir := t.TempDir()
	queue.TaskLogDir = dir
	queue.KeptLogLines = 5
	defer queue.Dispose()
	for i := 0; i < 25; i++ {
		process := testsupport.NewFakeRunningProcess()
		version := fmt.Sprintf("9.%d", i)
		runner.OnStart("install --yes maven@"+version, func() *testsupport.FakeRunningProcess { return process })
		task := queue.Enqueue(mustCommand(cli.Install("maven", version)))
		waitFor(t, "running", func() bool { return task.Status() == state.TaskRunning })
		process.WriteStdout("boom\n")
		process.Exit(1)
		waitFor(t, "failure", func() bool { return task.Status() == state.TaskFailed })
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > 20 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Errorf("want at most 20 log files, got %d: %v", len(entries), names)
	}
}

// An undo names the clearing that it takes back, and takes nothing back where another clearing came since.
func TestAnUndoOfAClearingTakesBackItsOwnAlone(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 0, 0)
	defer queue.Dispose()
	done := func(version string) {
		process := testsupport.NewFakeRunningProcess()
		runner.OnStart("install --yes maven@"+version, func() *testsupport.FakeRunningProcess { return process })
		task := queue.Enqueue(mustCommand(cli.Install("maven", version)))
		waitFor(t, "running", func() bool { return task.Status() == state.TaskRunning })
		process.Exit(0)
		waitFor(t, "the end", func() bool { return !task.Status().IsActive() })
	}
	done("9.1")
	first := queue.ClearFinished()
	done("9.2")
	second := queue.ClearFinished()
	if first == 0 || second == first {
		t.Fatalf("the clearings %d and %d", first, second)
	}
	if got := queue.RestoreClearing(first); got != 0 {
		t.Errorf("an earlier clearing gave back %d tasks", got)
	}
	if got := queue.RestoreClearing(second); got != 1 || len(queue.Tasks()) != 1 {
		t.Errorf("the latest clearing gave back %d tasks", got)
	}
	queue.ClearFinished()
	if got := queue.ClearFinished(); got != 0 {
		t.Errorf("a clearing of nothing is numbered %d", got)
	}
}

// outlived runs commands as its FakeProcessRunner does, but their processes go on after they are told to end, until the
// test ends them, as vfox does while it undoes what it moved.
type outlived struct{ *testsupport.FakeProcessRunner }

func (r outlived) Start(executable string, args []string, options core.ProcessOptions, listener core.ProcessListener) (core.RunningProcess, error) {
	process, err := r.FakeProcessRunner.Start(executable, args, options, listener)
	if fake, ok := process.(*testsupport.FakeRunningProcess); ok && err == nil {
		return deafProcess{fake}, nil
	}
	return process, err
}

// deafProcess is a process that does not end as it is told to.
type deafProcess struct {
	*testsupport.FakeRunningProcess
}

func (deafProcess) Kill() {}

// A task that was cancelled while it ran is not finished before its process has ended: clearing the finished tasks
// leaves it, and the queue does not forget it for those that finished since. The moves that have ended are counted also
// once their tasks are cleared.
// A move that is cancelled before it starts moved nothing, so it does not count as a move that has ended.
func TestAMoveCancelledBeforeItStartsDoesNotCount(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	blocker := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes maven@1", func() *testsupport.FakeRunningProcess { return blocker })
	cli := testClient(runner)
	queue := state.NewTaskQueue(cli, 0, 0)
	t.Cleanup(queue.Dispose)
	t.Cleanup(func() { blocker.Exit(0) })
	view := queue.View(env.LocalID, cli, "")
	first := queue.Enqueue(mustCommand(cli.Install("maven", "1")))
	waitFor(t, "the install to start", func() bool { return first.Status() == state.TaskRunning })
	move := queue.Enqueue(mustCommand(cli.Migrate(filepath.Join(t.TempDir(), "new"))))
	queue.Cancel(move)
	blocker.Exit(0)
	<-first.Done()
	<-move.Done()
	if ended := view.MovesEnded(); ended != 0 {
		t.Errorf("a move that never started counts as ended: %d", ended)
	}
}

func TestACancelledTaskIsNotFinishedBeforeItsProcessHasEnded(t *testing.T) {
	runner := testsupport.NewFakeProcessRunner()
	process := testsupport.NewFakeRunningProcess()
	// vfox moves the versions to an absolute folder, which has a drive on Windows.
	folder := filepath.Join(t.TempDir(), "new")
	runner.OnStart("migrate "+folder, func() *testsupport.FakeRunningProcess { return process })
	config := vfox.DefaultLaunchConfig()
	config.Executable = "vfox"
	cli := vfox.NewClient(outlived{runner}, config)
	queue := state.NewTaskQueue(cli, 0, 1)
	t.Cleanup(queue.Dispose)
	t.Cleanup(func() { process.Exit(-15) })
	view := queue.View(env.LocalID, cli, "")
	task := queue.Enqueue(mustCommand(cli.Migrate(folder)))
	waitFor(t, "the move to start", func() bool { return len(runner.Calls("migrate")) == 1 })
	queue.Cancel(task)
	if queue.HasFinished() || view.HasFinished() || queue.ClearFinished() != 0 || len(queue.Tasks()) != 1 {
		t.Errorf("a move that vfox still ends counts as finished: %d tasks", len(queue.Tasks()))
	}
	for _, version := range []string{"1", "2", "3"} {
		queue.Cancel(queue.Enqueue(mustCommand(cli.Install("maven", version))))
	}
	if !slices.Contains(queue.Tasks(), task) {
		t.Error("a move that vfox still ends is forgotten")
	}
	if ended := view.MovesEnded(); ended != 0 {
		t.Errorf("%d moves have ended", ended)
	}
	process.Exit(-15)
	<-task.Done()
	if ended := view.MovesEnded(); ended != 1 {
		t.Errorf("%d moves have ended", ended)
	}
	if queue.ClearFinished() == 0 || slices.Contains(queue.Tasks(), task) || view.MovesEnded() != 1 {
		t.Errorf("the move that has ended is not cleared: %d tasks, %d moves ended", len(queue.Tasks()), view.MovesEnded())
	}
}
