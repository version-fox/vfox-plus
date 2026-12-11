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
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// dataClient is a client of a vfox whose home folder is home, with the variables
// of more.
func dataClient(runner *testsupport.FakeProcessRunner, home string, more map[string]string) *vfox.Client {
	config := vfox.DefaultLaunchConfig()
	config.Executable = "vfox"
	variable := "HOME"
	if runtime.GOOS == "windows" {
		variable = "USERPROFILE"
	}
	config.BaseEnvironment = map[string]string{variable: home}
	for name, value := range more {
		config.BaseEnvironment[name] = value
	}
	return vfox.NewClient(runner, config)
}

// dataHome is a home folder whose folder of vfox is there, as it is once vfox has
// run, and the file of the lock of that folder. The files that Windows locks in
// the place of folders go into a folder of the test, not into %ProgramData%.
func dataHome(t *testing.T) (home, lock string) {
	t.Helper()
	t.Setenv("ProgramData", t.TempDir())
	home = t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".vfox"), 0o750); err != nil {
		t.Fatal(err)
	}
	return home, filepath.Join(home, ".vfox", core.DataLockName)
}

// How long heldBy waits, where the test expects the lock to be held and where it
// expects it free, as the tests of core.ProcessLock do. A lock that is free is taken
// at once, however long the wait, so the wait for one that is held is as short as a
// test can bear, and the one for a lock that should be free long enough for a
// computer that is slow to get to it: the first try on a lock file that was just
// made took more than 300 ms once on the runner of Windows on Arm.
const (
	expectedHeld = 300 * time.Millisecond
	expectedFree = 5 * time.Second
)

// heldBy reports whether probe cannot take its lock within wait, as another process
// that waits for it: the lock is taken by someone else.
func heldBy(t *testing.T, probe *core.ProcessLock, wait time.Duration) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	err := probe.LockContext(ctx)
	if err == nil {
		probe.Unlock()
		return false
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	return true
}

// The applications of two settings folders, of two users or of one with two
// configurations, on one vfox data directory take turns: the lock is in the data
// directory, not next to the settings, which each has its own of (#212).
func TestTwoSettingsFoldersOnOneDataDirectoryTakeTurns(t *testing.T) {
	home, lock := dataHome(t)
	runners := []*testsupport.FakeProcessRunner{testsupport.NewFakeProcessRunner(), testsupport.NewFakeProcessRunner()}
	processes := []*testsupport.FakeRunningProcess{testsupport.NewFakeRunningProcess(), testsupport.NewFakeRunningProcess()}
	var queues []*state.TaskQueue
	var clients []*vfox.Client
	for i, runner := range runners {
		runner.OnStart("install --yes nodejs@24", func() *testsupport.FakeRunningProcess { return processes[i] })
		cli := dataClient(runner, home, nil)
		queue := state.NewTaskQueue(cli, 3, 2)
		t.Cleanup(queue.Dispose)
		queue.LockPath = filepath.Join(t.TempDir(), "vfox-plus", "tasks.lock")
		queues, clients = append(queues, queue), append(clients, cli)
	}

	first := queues[0].Enqueue(mustCommand(clients[0].Install("nodejs", "24")))
	waitFor(t, "the first command to start", func() bool { return len(runners[0].Calls("install")) == 1 })
	second := queues[1].Enqueue(mustCommand(clients[1].Install("nodejs", "24")))
	time.Sleep(300 * time.Millisecond)
	if got := runners[1].Calls("install"); len(got) != 0 {
		t.Fatalf("the second application ran %v while the first one installs into the same data directory", got)
	}
	if second.Status() != state.TaskRunning {
		t.Errorf("the task that waits is %v", second.Status())
	}
	if _, err := os.Stat(lock); err != nil {
		t.Errorf("the lock is not in the data directory: %v", err)
	}

	processes[0].Exit(0)
	waitFor(t, "the second command to start once the first one ended", func() bool { return len(runners[1].Calls("install")) == 1 })
	processes[1].Exit(0)
	waitFor(t, "both to succeed", func() bool {
		return first.Status() == state.TaskSucceeded && second.Status() == state.TaskSucceeded
	})
}

// A task takes the lock of its data directory first and that next to the settings
// after it, which is all that a vfox+ from before the locks of the data directories
// takes: an old one that holds it makes the new one wait, holding the lock of the
// data directory meanwhile, and a new one that runs makes an old one wait.
func TestATaskTakesTheLockOfItsDataDirectoryBeforeTheOneNextToTheSettings(t *testing.T) {
	home, lock := dataHome(t)
	runner := testsupport.NewFakeProcessRunner()
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes nodejs@24", func() *testsupport.FakeRunningProcess { return process })
	cli := dataClient(runner, home, nil)
	queue := state.NewTaskQueue(cli, 3, 2)
	t.Cleanup(queue.Dispose)
	queue.LockPath = filepath.Join(t.TempDir(), "tasks.lock")
	release := holdTheLock(t, queue.LockPath)

	task := queue.Enqueue(mustCommand(cli.Install("nodejs", "24")))
	time.Sleep(150 * time.Millisecond)
	if got := runner.Calls("install"); len(got) != 0 {
		t.Fatalf("the command ran while an old vfox+ holds the lock next to the settings: %v", got)
	}
	if !heldBy(t, core.NewSharedLock(lock), expectedHeld) {
		t.Error("the task that waits for the lock next to the settings does not hold that of the data directory")
	}

	release()
	waitFor(t, "the command to start", func() bool { return len(runner.Calls("install")) == 1 })
	if !heldBy(t, core.NewProcessLock(queue.LockPath), expectedHeld) {
		t.Error("an old vfox+ does not wait for the task that runs")
	}
	if !heldBy(t, core.NewSharedLock(lock), expectedHeld) {
		t.Error("another vfox+ does not wait for the task that runs")
	}
	process.Exit(0)
	waitFor(t, "the task to succeed", func() bool { return task.Status() == state.TaskSucceeded })
	if heldBy(t, core.NewProcessLock(queue.LockPath), expectedFree) || heldBy(t, core.NewSharedLock(lock), expectedFree) {
		t.Error("a lock is still held after the task")
	}
}

// filesIn are the names of what is in directory.
func filesIn(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// Every data directory of the command is locked: the folder of vfox in the home,
// VFOX_HOME and storage.sdkPath, which vfox says. The folders of vfox hold a lock
// inside as well, and nothing is made in that of storage.sdkPath, which `vfox
// migrate` would refuse to move then. A task of another environment locks none of
// those of the computer.
func TestATaskLocksEveryDataDirectoryOfItsCommand(t *testing.T) {
	home, own := dataHome(t)
	shared, storage := t.TempDir(), t.TempDir()
	runner := testsupport.NewFakeProcessRunner()
	runner.On("config storage.sdkPath", core.ProcessOutput{Stdout: storage + "\n"})
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes nodejs@24", func() *testsupport.FakeRunningProcess { return process })
	cli := dataClient(runner, home, map[string]string{"VFOX_HOME": shared})
	queue := state.NewTaskQueue(cli, 3, 2)
	t.Cleanup(queue.Dispose)
	queue.LockPath = filepath.Join(t.TempDir(), "tasks.lock")
	folders := []string{filepath.Dir(own), shared, storage}
	// The files inside the folders of vfox, and that beside the folder of the
	// installations, which another machine that shares it sees.
	files := []string{own, filepath.Join(shared, core.DataLockName), storage + core.DataLockName}
	// A probe of a file makes it, where it is not there.
	locks := func() []*core.ProcessLock {
		var found []*core.ProcessLock
		for _, folder := range folders {
			found = append(found, core.NewDataDirectoryLock(folder, false))
		}
		for _, file := range files {
			found = append(found, core.NewSharedLock(file))
		}
		return found
	}

	elsewhere := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes java@21", func() *testsupport.FakeRunningProcess { return elsewhere })
	view := queue.View("container:x", cli, filepath.Join(t.TempDir(), "tasks-x.lock"))
	other := view.Enqueue(mustCommand(cli.Install("java", "21")))
	waitFor(t, "the command of the other environment to start", func() bool { return len(runner.Calls("install --yes java")) == 1 })
	for i, lock := range locks() {
		if heldBy(t, lock, expectedFree) {
			t.Errorf("a task of another environment holds lock %d of the computer", i)
		}
	}
	elsewhere.Exit(0)
	waitFor(t, "the task of the other environment to succeed", func() bool { return other.Status() == state.TaskSucceeded })

	task := queue.Enqueue(mustCommand(cli.Install("nodejs", "24")))
	waitFor(t, "the command to start", func() bool { return len(runner.Calls("install --yes nodejs")) == 1 })
	for i, lock := range locks() {
		if !heldBy(t, lock, expectedHeld) {
			t.Errorf("the task does not hold lock %d", i)
		}
	}
	if found := filesIn(t, storage); len(found) != 0 {
		t.Errorf("the task made %q in the folder of the installations", found)
	}
	process.Exit(0)
	waitFor(t, "the task to succeed", func() bool { return task.Status() == state.TaskSucceeded })
	if found := filesIn(t, storage); len(found) != 0 {
		t.Errorf("the task left %q in the folder of the installations", found)
	}
}

// Nothing is made in the folder of storage.sdkPath, even where that is VFOX_HOME as
// well, whose installations it holds then.
func TestNothingIsMadeInTheFolderOfStorageSdkPathThatIsAlsoVfoxHome(t *testing.T) {
	home, _ := dataHome(t)
	both := t.TempDir()
	runner := testsupport.NewFakeProcessRunner()
	runner.On("config storage.sdkPath", core.ProcessOutput{Stdout: both + "\n"})
	process := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes nodejs@24", func() *testsupport.FakeRunningProcess { return process })
	cli := dataClient(runner, home, map[string]string{"VFOX_HOME": both})
	queue := state.NewTaskQueue(cli, 3, 2)
	t.Cleanup(queue.Dispose)
	queue.LockPath = filepath.Join(t.TempDir(), "tasks.lock")

	task := queue.Enqueue(mustCommand(cli.Install("nodejs", "24")))
	waitFor(t, "the command to start", func() bool { return len(runner.Calls("install --yes nodejs")) == 1 })
	if !heldBy(t, core.NewDataDirectoryLock(both, false), expectedHeld) {
		t.Error("the folder is not locked")
	}
	if found := filesIn(t, both); len(found) != 0 {
		t.Errorf("the task made %q in the folder of the installations", found)
	}
	process.Exit(0)
	waitFor(t, "the task to succeed", func() bool { return task.Status() == state.TaskSucceeded })
}

// Cancelling a task that waits for the lock of its data directory, which another
// vfox+ holds, ends the wait at once: the command never runs, and the next task
// waits in its place (#193).
func TestCancellingATaskThatWaitsForTheLockOfItsDataDirectory(t *testing.T) {
	home, lock := dataHome(t)
	runner := testsupport.NewFakeProcessRunner()
	cli := dataClient(runner, home, nil)
	queue := state.NewTaskQueue(cli, 3, 2)
	t.Cleanup(queue.Dispose)
	queue.LockPath = filepath.Join(t.TempDir(), "tasks.lock")
	other := core.NewSharedLock(lock)
	if err := other.Lock(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(other.Unlock)

	a := queue.Enqueue(mustCommand(cli.Install("nodejs", "24")))
	b := queue.Enqueue(mustCommand(cli.Install("java", "21")))
	time.Sleep(150 * time.Millisecond)
	queue.Cancel(a)
	select {
	case <-a.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled task does not end while it waits for the lock of its data directory")
	}
	if _, ok := a.StartedAt(); a.Status() != state.TaskCancelled || ok {
		t.Errorf("the cancelled task is %v, with a start %t", a.Status(), ok)
	}
	waitFor(t, "b to take the place of a", func() bool { return b.Status() == state.TaskRunning })
	if got := runner.Calls("install"); len(got) != 0 {
		t.Fatalf("a command started while another vfox+ holds the lock: %v", got)
	}
	other.Unlock()
	waitFor(t, "b to run once the lock is free", func() bool { return b.Status() == state.TaskSucceeded })
	if got := runner.Calls("install --yes nodejs"); len(got) != 0 {
		t.Errorf("the command of the cancelled task ran: %v", got)
	}
}

// A task asks vfox for its storage.sdkPath before it takes its locks, and a vfox
// that does not answer, such as one on a disk that stalls, does not keep a task that
// is cancelled, or a queue that is disposed of, waiting: the question ends with the
// task.
func TestCancellingATaskEndsTheQuestionOfTheStorageOfVfox(t *testing.T) {
	home, _ := dataHome(t)
	var questions atomic.Int32
	asked := make(chan struct{}, 4)
	runner := testsupport.NewFakeProcessRunner()
	runner.OnRun("config storage.sdkPath", func(options core.ProcessOptions) (core.ProcessOutput, error) {
		// The first and the third question are never answered.
		n := questions.Add(1)
		asked <- struct{}{}
		if n != 1 && n != 3 {
			return core.ProcessOutput{}, nil
		}
		if options.Context == nil {
			return core.ProcessOutput{}, errors.New("a query without a context never ends")
		}
		<-options.Context.Done()
		return core.ProcessOutput{}, options.Context.Err()
	})
	cli := dataClient(runner, home, nil)
	queue := state.NewTaskQueue(cli, 3, 2)
	t.Cleanup(queue.Dispose)
	queue.LockPath = filepath.Join(t.TempDir(), "tasks.lock")
	question := func() {
		t.Helper()
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
			t.Fatal("vfox was not asked for its storage.sdkPath")
		}
	}

	a := queue.Enqueue(mustCommand(cli.Install("nodejs", "24")))
	question()
	b := queue.Enqueue(mustCommand(cli.Install("java", "21")))
	queue.Cancel(a)
	select {
	case <-a.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled task does not end while vfox does not say its storage.sdkPath")
	}
	if _, ok := a.StartedAt(); a.Status() != state.TaskCancelled || ok {
		t.Errorf("the cancelled task is %v, with a start %t", a.Status(), ok)
	}
	question()
	waitFor(t, "b to run in the place of a", func() bool { return b.Status() == state.TaskSucceeded })
	if got := runner.Calls("install --yes nodejs"); len(got) != 0 {
		t.Errorf("the command of the cancelled task ran: %v", got)
	}

	// Disposing of the queue ends the question too.
	queue.Enqueue(mustCommand(cli.Install("go", "1")))
	question()
	disposed := make(chan struct{})
	go func() {
		defer close(disposed)
		queue.Dispose()
	}()
	select {
	case <-disposed:
	case <-time.After(5 * time.Second):
		t.Fatal("disposing of the queue waits for the question")
	}
}

// A data directory that cannot be locked, such as a folder of installations that
// the user may not read, in a folder that the user may not write, is not locked,
// and the task runs all the same: its log says so, which is not its summary.
func TestADataDirectoryThatCannotBeLockedIsSaidAndTheTaskRuns(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder that the user may neither read nor make a file beside")
	}
	home, _ := dataHome(t)
	parent := t.TempDir()
	storage := filepath.Join(parent, "sdks")
	if err := os.Mkdir(storage, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []struct {
		path string
		mode os.FileMode
	}{{storage, 0o111}, {parent, 0o555}} {
		if err := os.Chmod(folder.path, folder.mode); err != nil { //nolint:gosec // G302: a folder that its user may not use is what the test is about.
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(folder.path, 0o750) }) //nolint:gosec // G302: the mode of a temporary folder, so that it can be removed.
	}
	runner := testsupport.NewFakeProcessRunner()
	runner.On("config storage.sdkPath", core.ProcessOutput{Stdout: storage + "\n"})
	cli := dataClient(runner, home, nil)
	queue := state.NewTaskQueue(cli, 3, 2)
	t.Cleanup(queue.Dispose)
	queue.LockPath = filepath.Join(t.TempDir(), "tasks.lock")

	task := queue.Enqueue(mustCommand(cli.Use("nodejs", "24", core.UseScopeGlobal, "")))
	waitFor(t, "the task to end", func() bool { return !task.Status().IsActive() })
	if task.Status() != state.TaskSucceeded {
		message, _ := task.ErrorMessage()
		t.Fatalf("the task is %v: %s", task.Status(), message)
	}
	log := strings.Join(task.Log(), "\n")
	if !strings.Contains(log, "vfox+ did not lock "+storage) || !strings.Contains(log, "permission denied") {
		t.Errorf("the log does not say that the data directory was not locked: %q", log)
	}
	if line, ok := task.LastLine(); ok {
		t.Errorf("the summary of the task is %q", line)
	}
}

// lockingRunner is the runner of another environment whose processes take the
// locks of its data directories there before their command, as that of a
// container does: it says that it did not lock the folders of unlocked, and the
// command of a process has started once started is set.
type lockingRunner struct {
	*testsupport.FakeProcessRunner
	started  *atomic.Bool
	unlocked []string
}

func (r lockingRunner) Start(executable string, args []string, options core.ProcessOptions, listener core.ProcessListener) (core.RunningProcess, error) {
	process, err := r.FakeProcessRunner.Start(executable, args, options, listener)
	if err != nil {
		return nil, err
	}
	if told, ok := listener.(core.UnlockedListener); ok {
		for _, directory := range r.unlocked {
			told.Unlocked(directory)
		}
	}
	return lockingProcess{RunningProcess: process, started: r.started}, nil
}

// lockingProcess is a process of a lockingRunner.
type lockingProcess struct {
	core.RunningProcess
	started *atomic.Bool
}

func (p lockingProcess) Started() bool { return p.started.Load() }

// A task of another environment asks its runner for the locks of the data
// directories there, after the lock of the environment next to the settings; one
// of the computer does not, since the queue takes those itself, and neither does
// one without the locks. A folder that the runner did not lock is in the log, and
// a task that is cancelled before its command started, while it waited for the
// locks inside, ends as one that waited on the computer: without a start.
func TestATaskOfAnotherEnvironmentHoldsTheLocksOfItsDataDirectoriesThere(t *testing.T) {
	local := testsupport.NewFakeProcessRunner()
	queue := state.NewTaskQueue(testClient(local), 3, 2)
	t.Cleanup(queue.Dispose)
	settings := t.TempDir()
	queue.LockPath = filepath.Join(settings, "tasks.lock")
	runner := testsupport.NewFakeProcessRunner()
	var started atomic.Bool
	config := vfox.VfoxLaunchConfig{Executable: "vfox", NeutralDirectory: "/", OS: "linux"}
	cli := vfox.NewClient(lockingRunner{FakeProcessRunner: runner, started: &started, unlocked: []string{"/srv/vfox"}}, config)
	view := queue.View("container:x", cli, filepath.Join(settings, "tasks-x.lock"))

	waiting := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes nodejs@24", func() *testsupport.FakeRunningProcess { return waiting })
	task := view.Enqueue(mustCommand(cli.Install("nodejs", "24")))
	waitFor(t, "the command to start", func() bool { return len(runner.Calls("install")) == 1 })
	if call := runner.Calls("install")[0]; !call.DataLock {
		t.Error("the task of another environment does not ask for the locks of its data directories")
	}
	waitFor(t, "the note", func() bool { return len(task.Log()) == 1 })
	if log := task.Log()[0]; log != "vfox+ did not lock /srv/vfox, so this task does not wait for other processes that change it." {
		t.Errorf("the log is %q", log)
	}
	view.Cancel(task)
	waitFor(t, "the task to end", func() bool { return !task.Status().IsActive() })
	<-task.Done()
	if _, ok := task.StartedAt(); task.Status() != state.TaskCancelled || ok {
		t.Errorf("the task that waited inside is %v, with a start %t", task.Status(), ok)
	}
	if _, ok := task.ExitCode(); ok {
		t.Error("a command that never started has an exit code")
	}

	// One whose command started ends as a cancelled command does.
	started.Store(true)
	running := testsupport.NewFakeRunningProcess()
	runner.OnStart("install --yes java@21", func() *testsupport.FakeRunningProcess { return running })
	ran := view.Enqueue(mustCommand(cli.Install("java", "21")))
	waitFor(t, "the second command to start", func() bool { return len(runner.Calls("install --yes java")) == 1 })
	view.Cancel(ran)
	<-ran.Done()
	if _, ok := ran.StartedAt(); ran.Status() != state.TaskCancelled || !ok {
		t.Errorf("the task whose command ran is %v, with a start %t", ran.Status(), ok)
	}

	// The computer takes its locks itself, and a queue without locks takes none.
	queue.Enqueue(mustCommand(testClient(local).Install("go", "1")))
	waitFor(t, "the command of the computer", func() bool { return len(local.Calls("install")) == 1 })
	if local.Calls("install")[0].DataLock {
		t.Error("a task of the computer asks its runner for the locks")
	}
	unlocked := queue.View("container:y", cli, "")
	unlocked.Enqueue(mustCommand(cli.Install("go", "1")))
	waitFor(t, "the command without locks", func() bool { return len(runner.Calls("install --yes go")) == 1 })
	if runner.Calls("install --yes go")[0].DataLock {
		t.Error("a task without locks asks for those of its data directories")
	}
}
