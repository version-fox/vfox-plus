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

package state

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// TaskStatus is the life cycle of a VfoxTask:
//
//   - TaskQueued: waiting for earlier tasks to finish;
//   - TaskRunning: the vfox process is running, or is about to: while another
//     process holds the lock of the tasks, the task waits for it first;
//   - TaskSucceeded: vfox exited with code zero;
//   - TaskFailed: vfox could not be started or exited with a non-zero code;
//   - TaskCancelled: the user cancelled the task. If vfox had not started yet, it
//     never does.
type TaskStatus string

// The task states.
const (
	TaskQueued    TaskStatus = "queued"
	TaskRunning   TaskStatus = "running"
	TaskSucceeded TaskStatus = "succeeded"
	TaskFailed    TaskStatus = "failed"
	TaskCancelled TaskStatus = "cancelled"
)

// IsActive reports whether a task with this status has not finished yet.
func (s TaskStatus) IsActive() bool { return s == TaskQueued || s == TaskRunning }

const (
	// summaryLines is how many lines of each output stream a task keeps for
	// the summary of a failure, which only reads the last ones.
	summaryLines = 200
	// defaultMaxLogLines is how many log lines a task keeps by default.
	defaultMaxLogLines = 2000
	// defaultKeptLogLines is how many log lines a finished task keeps by
	// default. The rest is counted as dropped: finished tasks dominate the
	// queue, so only the tail that diagnoses failures stays in memory.
	defaultKeptLogLines = 500
	// failedLogFileMaxBytes caps one spilled task log at 4 MiB: vfox commands
	// are finite, so anything beyond that is a runaway plugin, and the disk
	// must not fill up while the user decides to cancel it.
	failedLogFileMaxBytes = 4 << 20
	// maxKeptLogFiles caps how many failed task logs the log directory keeps.
	// Filenames start with the creation time, so pruning the oldest keeps the
	// newest, across restarts too.
	maxKeptLogFiles = 20
	// defaultMaxFinishedTasks is how many finished tasks the queue keeps by
	// default.
	defaultMaxFinishedTasks = 50
)

// VfoxTask is one execution of a state-changing vfox.VfoxCommand. It is
// created by TaskQueue.
//
// Its fields change on the goroutines that read the output of the process;
// the accessors are safe to call from any goroutine. The status changes only
// through the methods below, each of which is one atomic transition, so that
// a task which was cancelled never turns into a success afterwards.
type VfoxTask struct {
	Notifier
	// ID is the sequential identifier, unique within a TaskQueue.
	ID int
	// Command is the command that is executed.
	Command vfox.VfoxCommand
	// Environment is the ID of the environment that the command runs in (see
	// package env).
	Environment string
	// CreatedAt is when the task was queued.
	CreatedAt time.Time
	// taken is the value and project link option that the command actually took
	// away, read while the task held the locks and before vfox started. An Undo
	// writes this back rather than what a page showed before it was refreshed.
	taken      TakenValue
	takenKnown bool
	takenReady bool
	// takenErr is why that value could not be read, where the read failed (see takenError).
	takenErr  error
	takenDone chan struct{}
	// watch asks the queue to read the installed SDKs of the environment before the command starts and once it has succeeded,
	// with the locks held (see TaskView.EnqueueWatched), and around is what it read; the mutex of the task guards it.
	watch  bool
	around InstalledAround
	// gate, where set, says whether the command may still run once its turn comes (see TaskView.EnqueueGated). It is set before
	// the task is listed, and taken off by a request for the same command without one (see dropGate); the mutex of the task
	// guards it.
	gate func(context.Context) error
	// wrote is the version that the project file asked for once a use in a project succeeded (see Wrote); the mutex of the
	// task guards it.
	wrote        string
	lane         *lane
	maxLogLines  int
	keptLogLines int
	logDir       string
	logFile      *os.File
	logPath      string
	logKept      bool
	// logClosed is set once the task finished: a line that comes after is not written to a new file.
	logClosed bool
	// logLock is held while the task writes its log, so that pruning leaves the file of a task that runs,
	// in this process or another.
	logLock  *flock.Flock
	logBytes int64
	mu       sync.Mutex
	lines    []string
	// notes are the lines of lines that the application wrote (see note).
	notes        []string
	stdoutLines  []string
	stderrLines  []string
	dropped      int
	process      core.RunningProcess
	status       TaskStatus
	progress     float64
	hasProgress  bool
	stage        vfox.InstallStage
	startedAt    time.Time
	hasStarted   bool
	finishedAt   time.Time
	hasFinished  bool
	exitCode     int
	hasExitCode  bool
	errorMessage string
	hasError     bool
	// errorCode names the reason of a failure that has one (see codedError), empty where it has none.
	errorCode string
	// finalizer releases a resource the task owns, such as the private copy
	// of a local plugin file. It runs exactly once, when the task is
	// announced as finished, cancelled before it ran or when the queue is
	// disposed. It is set when the task is enqueued, so that a task which
	// finishes immediately cannot outrun the registration of the resource.
	finalizer func()
	// remake, when set, makes the command again for a retry (see Remake), and
	// origin is the first task of those that a retry made of one another: it is
	// itself for the first.
	remake Remake
	origin *VfoxTask
	// ctx ends when the task is cancelled or its queue is disposed of, and stop ends
	// it. The wait for the lock of another process, which has no limit of its own,
	// ends with it, so that cancelling the task, or quitting, does not wait for that
	// process.
	ctx  context.Context
	stop context.CancelFunc
	// done is closed once the task has been announced as finished.
	done      chan struct{}
	announced sync.Once
}

// readsBeforeStart says that the queue reads, with the locks held and before vfox starts, what the command takes away: what an
// unuse or an alias unset takes (see vfox.VfoxCommand.TakesAway), and, for a use in a project, the project file as it was, which
// the undo of a plan puts back (see VfoxTask.Taken). A global use replaces what its watched task reads around it instead (see
// VfoxTask.Around).
func readsBeforeStart(command vfox.VfoxCommand) bool {
	return command.TakesAway() || command.Operation == vfox.OperationUse && command.WorkingDirectory != ""
}

// newTask makes a task of command, which reads what it takes away before it starts where reads is set (see readsBeforeStart).
func newTask(id int, command vfox.VfoxCommand, maxLogLines, keptLogLines int, logDir string, reads bool) *VfoxTask {
	if maxLogLines <= 0 {
		maxLogLines = defaultMaxLogLines
	}
	if keptLogLines <= 0 {
		keptLogLines = defaultKeptLogLines
	}
	ctx, stop := context.WithCancel(context.Background())
	task := &VfoxTask{
		ID: id, Command: command, CreatedAt: time.Now(),
		maxLogLines: maxLogLines, keptLogLines: keptLogLines, logDir: logDir, status: TaskQueued,
		ctx: ctx, stop: stop, done: make(chan struct{}), takenDone: make(chan struct{}),
	}
	if !reads {
		task.takenReady, task.takenKnown = true, true
		close(task.takenDone)
	}
	return task
}

// Done is closed once the task has finished and the listeners of its queue have
// been told. That of a task that the disposal of the queue drops before it ran
// stays open.
func (t *VfoxTask) Done() <-chan struct{} { return t.done }

// InstalledAround is what the installed SDKs of the environment were just before a watched task started and just after it
// succeeded, as read with the locks of the task held: what the task changed, whatever a list that was loaded earlier says,
// and whatever the name that the command was given resolves to (`latest`, `22`).
type InstalledAround struct {
	Before, After []core.InstalledSdk
	// BeforeKnown and AfterKnown say that the list was read: a list that could not be read is no empty one, and what is
	// taken back by the difference of the two is not taken back where one of them is unknown.
	BeforeKnown, AfterKnown bool
}

// Around returns the installed SDKs that the queue read around a watched task. It is the zero value for a task that was not
// watched, and has no After before the task has been announced as finished.
func (t *VfoxTask) Around() InstalledAround {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.around
}

func (t *VfoxTask) gateNow() func(context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.gate
}

// dropGate has the command run without being asked, where its turn has not come yet.
func (t *VfoxTask) dropGate() {
	t.mu.Lock()
	t.gate = nil
	t.mu.Unlock()
}

func (t *VfoxTask) setBefore(installed []core.InstalledSdk, known bool) {
	t.mu.Lock()
	t.around.Before, t.around.BeforeKnown = installed, known
	t.mu.Unlock()
}

func (t *VfoxTask) setAfter(installed []core.InstalledSdk, known bool) {
	t.mu.Lock()
	t.around.After, t.around.AfterKnown = installed, known
	t.mu.Unlock()
}

// Wrote is the version that the project file asked for of the plugin right after a use in a project succeeded, read under the
// locks of the task: what vfox wrote there, which is the installed version that the name of the command stands for (`22` as
// `22.21.0`, an alias as what it names), and not the name. It is in by the time the task says that it succeeded, and empty
// where the task is no such use, did not succeed, or the file could not be read.
func (t *VfoxTask) Wrote() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.wrote
}

func (t *VfoxTask) setWrote(version string) {
	t.mu.Lock()
	t.wrote = version
	t.mu.Unlock()
}

// finished reports whether the task has been announced as finished: its status is final, and what the queue reads of it
// after it ended is in.
func (t *VfoxTask) finished() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

// Taken is the value and project link option that the command actually took
// away, as read under the locks before vfox started, whether it is ready, and
// whether it could be read. An undo must not fall back to a stale page value
// where the computer tried to read it and could not.
func (t *VfoxTask) Taken() (value TakenValue, ready, known bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.taken, t.takenReady, t.takenKnown
}

// takenError is why the value that the command takes away could not be read before it started, where the read failed, and nil
// where it did not or was not made.
func (t *VfoxTask) takenError() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.takenErr
}

// setTakenError keeps why the read of the value failed (see takenError).
func (t *VfoxTask) setTakenError(err error) {
	t.mu.Lock()
	t.takenErr = err
	t.mu.Unlock()
}

// resetTaken says that no value was taken, as the command never started. It is
// used when a task was cancelled or its process could not be started after the
// read. The wait channel may already be closed, so its value is changed under
// the lock and readers take a fresh snapshot after it wakes.
func (t *VfoxTask) resetTaken() {
	t.mu.Lock()
	t.taken, t.takenKnown, t.takenReady = TakenValue{}, false, true
	select {
	case <-t.takenDone:
	default:
		close(t.takenDone)
	}
	t.mu.Unlock()
}

// readTaken runs read for task, and gives up as soon as the task ends: a cancelled task, or a disposed queue
// (which cancels every task), does not wait for a read that vfox has not answered. The query of vfox ends with
// the context that read is given, so a read that still runs then ends too.
func readTaken(task *VfoxTask, read func(context.Context, vfox.VfoxCommand) (TakenValue, error)) (TakenValue, error) {
	type answer struct {
		value TakenValue
		err   error
	}
	answered := make(chan answer, 1)
	go func() {
		value, err := read(task.ctx, task.Command)
		answered <- answer{value, err}
	}()
	select {
	case got := <-answered:
		return got.value, got.err
	case <-task.ctx.Done():
		return TakenValue{}, task.ctx.Err()
	}
}

// WaitTaken waits until the task read the value it takes away, or ended without
// one. It returns false when ctx ends first.
func (t *VfoxTask) WaitTaken(ctx context.Context) bool {
	t.mu.Lock()
	ready, done := t.takenReady, t.takenDone
	t.mu.Unlock()
	if ready {
		return true
	}
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	}
}

func (t *VfoxTask) setTaken(value TakenValue, known bool) {
	t.mu.Lock()
	if !t.takenReady {
		t.taken, t.takenKnown, t.takenReady = value, known, true
		close(t.takenDone)
	}
	t.mu.Unlock()
}

// Status returns the current status.
func (t *VfoxTask) Status() TaskStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

// Progress returns the download progress between 0 and 1, if vfox reported
// any.
func (t *VfoxTask) Progress() (float64, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.progress, t.hasProgress
}

// Stage returns the stage that an installation has reached, as vfox said, empty
// for another task and before vfox said any.
func (t *VfoxTask) Stage() vfox.InstallStage {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stage
}

// StartedAt returns when the process started.
func (t *VfoxTask) StartedAt() (time.Time, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.startedAt, t.hasStarted
}

// FinishedAt returns when the task finished.
func (t *VfoxTask) FinishedAt() (time.Time, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.finishedAt, t.hasFinished
}

// over reports whether the task has finished. One that was cancelled while it ran
// has once its process has ended: until then it is not cleared, nor forgotten.
func (t *VfoxTask) over() bool {
	_, finished := t.FinishedAt()
	return finished
}

// ExitCode returns the exit code of vfox, if it ran to completion.
func (t *VfoxTask) ExitCode() (int, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.exitCode, t.hasExitCode
}

// ErrorMessage returns a short description of the failure, if the task
// failed.
func (t *VfoxTask) ErrorMessage() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.errorMessage, t.hasError
}

// ErrorCode returns the code of the reason of the failure, such as TaskCodeUndoInUse, where the failure has one: a client says the
// words of the code in its own language, and the message otherwise. It is empty where the task did not fail, or its failure has none.
func (t *VfoxTask) ErrorCode() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.errorCode
}

// Log returns the output lines of the process (standard output and error
// interleaved), without progress bar redraws. Only the most recent lines
// are kept.
func (t *VfoxTask) Log() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.lines...)
}

// DroppedLines returns how many old lines were dropped from Log.
func (t *VfoxTask) DroppedLines() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.dropped
}

// LastLine returns the text that summarises a successful run, usually its
// last line, and whether there is one: a note of the application is none.
func (t *VfoxTask) LastLine() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.lines) == 0 || slices.Contains(t.notes, t.lines[len(t.lines)-1]) {
		return "", false
	}
	return t.lines[len(t.lines)-1], true
}

// note adds a line of the application to the log of the task, which says how the
// task ran, apart from what vfox wrote, such as a lock that it did not take. It is
// in the log and in its file, and in neither the summary of a failure nor that of
// a success.
func (t *VfoxTask) note(line string) {
	t.mu.Lock()
	if len(t.lines) == t.maxLogLines {
		t.dropped++
	}
	t.lines = appendTail(t.lines, line, t.maxLogLines)
	t.notes = append(t.notes, line)
	t.spillLocked(line)
	t.mu.Unlock()
	t.NotifyListeners()
}

func (t *VfoxTask) append(line string, isError bool) {
	t.mu.Lock()
	if t.Command.IsInstall() {
		if stage := vfox.ParseInstallStage(line); stage != "" && followsStage(t.stage, stage) {
			t.stage = stage
		}
	}
	if progress := vfox.ParseDownloadProgress(line); progress >= 0 {
		t.progress, t.hasProgress = progress, true
	} else {
		if isError {
			t.stderrLines = appendTail(t.stderrLines, line, summaryLines)
		} else {
			t.stdoutLines = appendTail(t.stdoutLines, line, summaryLines)
		}
		if len(t.lines) == t.maxLogLines {
			t.dropped++
		}
		t.lines = appendTail(t.lines, line, t.maxLogLines)
		t.spillLocked(line)
	}
	t.mu.Unlock()
	t.NotifyListeners()
}

// followsStage reports whether an installation at stage from can go on to
// stage to. vfox writes its progress bar to standard error and its words to
// standard output, which are read apart, so that the bar and the words can come
// out of order: the download follows the look-up only, and no look-up follows
// a download, which a checksum follows. A package of an installation after the
// first begins with a look-up of its own.
func followsStage(from, to vfox.InstallStage) bool {
	switch to {
	case vfox.StageDownloading:
		return from == "" || from == vfox.StageResolving || from == vfox.StageDownloading
	case vfox.StageResolving:
		return from != vfox.StageDownloading
	}
	return true
}

// appendTail appends line to lines and drops the oldest ones beyond limit.
func appendTail(lines []string, line string, limit int) []string {
	if len(lines) >= limit {
		copy(lines, lines[len(lines)-limit+1:])
		lines = lines[:limit-1]
	}
	return append(lines, line)
}

// summaryLocked returns the error summary of the collected output.
func (t *VfoxTask) summaryLocked() string {
	return vfox.SummarizeError(strings.Join(t.stdoutLines, "\n"), strings.Join(t.stderrLines, "\n"))
}

// begin moves a queued task to running. It reports whether the task was
// queued: a task that was cancelled in the meantime stays cancelled.
func (t *VfoxTask) begin() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.status != TaskQueued {
		return false
	}
	t.status = TaskRunning
	t.startedAt, t.hasStarted = time.Now(), true
	return true
}

// cancel moves an active task to cancelled. It returns the status the task
// had, and for a running task the process to kill, if it has started yet. A
// running task that has not started it waits for the lock of another process,
// or is about to: ending its context ends the wait.
func (t *VfoxTask) cancel() (TaskStatus, core.RunningProcess) {
	t.mu.Lock()
	defer t.mu.Unlock()
	previous := t.status
	switch previous {
	case TaskQueued:
		t.status = TaskCancelled
		t.finishedAt, t.hasFinished = time.Now(), true
		t.finishTakenLocked(TakenValue{}, false)
		t.stop()
	case TaskRunning:
		t.status = TaskCancelled
		t.errorMessage, t.hasError, t.errorCode = "", false, ""
		t.stop()
		return previous, t.process
	}
	return previous, nil
}

// abandon ends a task that was running but never started its command: it was
// cancelled, or its queue disposed of, while it waited for the lock of another
// process, on the computer or in its environment. It ends cancelled, as a task
// cancelled in the queue does, and without a start, since its command never ran.
func (t *VfoxTask) abandon() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.taken, t.takenKnown, t.takenReady = TakenValue{}, false, true
	select {
	case <-t.takenDone:
	default:
		close(t.takenDone)
	}
	t.process = nil
	t.status = TaskCancelled
	t.errorMessage, t.hasError, t.errorCode = "", false, ""
	t.startedAt, t.hasStarted = time.Time{}, false
	t.finishedAt, t.hasFinished = time.Now(), true
	// Its log holds the notes of the application at most.
	t.finishLogFile(false)
}

// attach records the started process. It reports whether the task was
// cancelled while the process was being spawned, in which case the caller
// kills the process.
func (t *VfoxTask) attach(process core.RunningProcess) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.process = process
	return t.status == TaskCancelled
}

// runningProcess returns the process of a running task.
func (t *VfoxTask) runningProcess() core.RunningProcess {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.process
}

// settle records how the process exited and moves the task to its final
// status, unless it was cancelled.
func (t *VfoxTask) settle(code int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.process = nil
	t.exitCode, t.hasExitCode = code, true
	t.finishedAt, t.hasFinished = time.Now(), true
	switch {
	case t.status == TaskCancelled:
	case code == 0:
		t.status = TaskSucceeded
		if t.Command.IsInstall() {
			// vfox says nothing of the stages of a version that it has already.
			t.stage = vfox.StageInstalled
		}
	default:
		t.status = TaskFailed
		message := t.summaryLocked()
		if message == "" {
			message = "vfox exited with code " + strconv.Itoa(code)
		}
		t.errorMessage, t.hasError, t.errorCode = message, true, ""
	}
	t.trimKeptLocked()
	t.finishLogFile(t.status == TaskFailed)
}

// trimKeptLocked drops all but the newest keptLogLines lines of a finished
// task. The caller holds t.mu.
func (t *VfoxTask) trimKeptLocked() {
	if kept := t.keptLogLines; kept > 0 && len(t.lines) > kept {
		t.dropped += len(t.lines) - kept
		t.lines = append([]string(nil), t.lines[len(t.lines)-kept:]...)
	}
}

// spillLocked appends line to the task's log file, opening it on first use.
// A task log is capped: anything beyond the cap stays out of the file, like
// older lines stay out of memory. The caller holds t.mu.
func (t *VfoxTask) spillLocked(line string) {
	if t.logDir == "" || t.logClosed || t.logBytes >= failedLogFileMaxBytes {
		return
	}
	if t.logFile == nil {
		if err := os.MkdirAll(t.logDir, 0o700); err != nil {
			t.logDir = ""
			return
		}
		path := filepath.Join(t.logDir, fmt.Sprintf("%020d-%d.log", t.CreatedAt.UnixNano(), t.ID))
		file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // The path is the task log in the log directory.
		if err != nil {
			t.logDir = ""
			return
		}
		t.logFile, t.logPath = file, path
		markRunningLog(path, true)
		// The lock is on a file beside the log, not on the log: on Windows a lock of the log would stop the writes of
		// the task itself.
		if lock := flock.New(path + ".lock"); lock != nil {
			if locked, err := lock.TryLock(); err == nil && locked {
				t.logLock = lock
			}
		}
	}
	if _, err := t.logFile.WriteString(line + "\n"); err != nil {
		_ = t.logFile.Close()
		t.logFile, t.logDir = nil, ""
		return
	}
	t.logBytes += int64(len(line) + 1)
	if t.logBytes >= failedLogFileMaxBytes {
		_ = t.logFile.Close()
		t.logFile = nil
	}
}

// finishLogFile closes the spilled log: failed tasks keep theirs, pruned to
// the newest files, while successful and cancelled tasks delete theirs. The
// caller holds t.mu.
func (t *VfoxTask) finishLogFile(keep bool) {
	t.logClosed = true
	if t.logFile != nil {
		_ = t.logFile.Close()
		t.logFile = nil
	}
	// The lock goes before the pruning, so that a kept log is not held by its own task.
	if t.logLock != nil {
		_ = t.logLock.Unlock()
		_ = os.Remove(t.logLock.Path())
		t.logLock = nil
	}
	if t.logPath == "" {
		return
	}
	path := t.logPath
	markRunningLog(path, false)
	if keep {
		t.logKept = true
		// The log that is kept is the newest of its kind, whatever its name says: it is never pruned by its own finish.
		pruneFailedLogs(filepath.Dir(path), path)
		return
	}
	_ = os.Remove(path)
	t.logPath, t.logKept = "", false
}

// runningLogs are the log files of the tasks that have not finished: pruning never removes one, since the task
// still writes to it and would otherwise keep a file that is gone.
var (
	runningLogsMu sync.Mutex
	runningLogs   = map[string]bool{}
)

func markRunningLog(path string, running bool) {
	runningLogsMu.Lock()
	defer runningLogsMu.Unlock()
	if running {
		runningLogs[path] = true
	} else {
		delete(runningLogs, path)
	}
}

// heldByAnother reports whether a task holds the lock beside the log at path: a task that runs, in this process
// or another. A log whose lock cannot be told is kept, which the next pruning tells again.
func heldByAnother(path string) bool {
	lock := flock.New(path + ".lock")
	locked, err := lock.TryLock()
	if err != nil {
		return true
	}
	if !locked {
		return true
	}
	_ = lock.Unlock()
	_ = os.Remove(lock.Path())
	return false
}

// LogFile returns the retained full log of a failed task, if any.
func (t *VfoxTask) LogFile() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.logPath, t.logKept && t.logPath != ""
}

// pruneFailedLogs keeps the newest failed task logs in dir: filenames start
// with the zero-padded creation time, so lexical order is chronological, and
// the bound holds across restarts and crashes, whose files simply join the
// pruning. Failures to read or delete are ignored: the next kept log prunes
// again.
//
// Logs of tasks that still run, and the one named by keep, are never removed.
func pruneFailedLogs(dir, keep string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	runningLogsMu.Lock()
	defer runningLogsMu.Unlock()
	var logs []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".log") {
			logs = append(logs, entry.Name())
		}
	}
	sort.Strings(logs)
	// Files of tasks that still run do not count against the bound, and are passed over; the kept one counts, but is
	// never removed. The oldest of the others go.
	var finished []string
	for _, name := range logs {
		if path := filepath.Join(dir, name); path == keep || !runningLogs[path] && !heldByAnother(path) {
			finished = append(finished, path)
		}
	}
	excess := len(finished) - maxKeptLogFiles
	for _, path := range finished {
		if excess <= 0 {
			break
		}
		if path == keep {
			continue
		}
		_ = os.Remove(path)
		_ = os.Remove(path + ".lock")
		excess--
	}
}

// forgetLogFile deletes a retained log file. Only finished tasks are
// forgotten, so no handle is open. The caller holds t.mu.
func (t *VfoxTask) forgetLogFile() {
	if t.logPath != "" {
		_ = os.Remove(t.logPath)
		t.logPath, t.logKept = "", false
	}
}

// forget lets go of what a finished task keeps on disk, as the queue does when it
// forgets the task: the file of its log.
func (t *VfoxTask) forget() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.forgetLogFile()
}

// fail moves the task to failed with message, unless it was cancelled.
func (t *VfoxTask) fail(message string) {
	t.failCoded(message, "")
}

// failCoded is fail with the code of the reason, which is empty where the reason has none (see ErrorCode).
func (t *VfoxTask) failCoded(message, code string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finishTakenLocked(TakenValue{}, false)
	t.process = nil
	t.finishedAt, t.hasFinished = time.Now(), true
	if t.status != TaskCancelled {
		t.status = TaskFailed
		t.errorMessage, t.hasError, t.errorCode = message, true, code
	}
	t.trimKeptLocked()
	t.finishLogFile(t.status == TaskFailed)
}

// finishTakenLocked closes the wait for a value where a task did not read it.
// The caller holds t.mu.
func (t *VfoxTask) finishTakenLocked(value TakenValue, known bool) {
	if !t.takenReady {
		t.taken, t.takenKnown, t.takenReady = value, known, true
		close(t.takenDone)
	}
}

// runFinalizer releases the resource the task owns, if any. It runs at most
// once, even when the queue is disposed while the task is running.
func (t *VfoxTask) runFinalizer() {
	if finalizer := t.takeFinalizer(); finalizer != nil {
		finalizer()
	}
}

// takeFinalizer is the finalizer of the task, which it gives out once.
func (t *VfoxTask) takeFinalizer() func() {
	t.mu.Lock()
	defer t.mu.Unlock()
	finalizer := t.finalizer
	t.finalizer = nil
	return finalizer
}

// taskOutput feeds the output of a process into a task, line by line.
type taskOutput struct {
	task   *VfoxTask
	mu     sync.Mutex
	stdout core.TerminalLineSplitter
	stderr core.TerminalLineSplitter
}

func (o *taskOutput) Stdout(chunk []byte) {
	o.mu.Lock()
	lines := o.stdout.Push(chunk)
	o.mu.Unlock()
	for _, line := range lines {
		o.task.append(line, false)
	}
}

func (o *taskOutput) Stderr(chunk []byte) {
	o.mu.Lock()
	lines := o.stderr.Push(chunk)
	o.mu.Unlock()
	for _, line := range lines {
		o.task.append(line, true)
	}
}

// Unlocked implements core.UnlockedListener: the runner of the environment did
// not lock a data directory there.
func (o *taskOutput) Unlocked(directory string) {
	o.task.note(unlockedNote(directory, nil))
}

func (o *taskOutput) close() {
	o.mu.Lock()
	stdout, stderr := o.stdout.Close(), o.stderr.Close()
	o.mu.Unlock()
	for _, line := range stdout {
		o.task.append(line, false)
	}
	for _, line := range stderr {
		o.task.append(line, true)
	}
}

// TaskQueue runs state-changing vfox commands.
//
// vfox does not lock its data directory, so concurrent installs, uses and
// removals could corrupt `.vfox.toml` or the symlinks. The queue therefore runs
// at most one command at a time in each environment, in the order they were
// enqueued, and commands of different environments side by side: each has a data
// directory of its own. The lock path of an environment, when set, extends that
// guarantee across processes (the applications of two users, or the end-to-end
// tests, may run side by side on one vfox data directory): every task holds
// cross-process locks while its process runs, that of each data directory of vfox
// that its command may change, in its environment, and the one on the file (see
// lock). An empty path disables them, as in tests.
//
// The queue itself enqueues for the environment of the machine of the
// application, with the client it was made for; View gives the queue of another
// environment.
type TaskQueue struct {
	Notifier
	// retryMu serialises the retries that make a command again: the check that a retry is not queued already and
	// the queuing of the new one must not interleave with another retry of the same task.
	retryMu sync.Mutex
	// MaxLogLines caps how many log lines each task keeps.
	MaxLogLines int
	// KeptLogLines caps how many log lines each finished task keeps. Older
	// lines are counted as dropped.
	KeptLogLines int
	// TaskLogDir spills the full log of every task to per-task files while it
	// runs. Successful and cancelled tasks delete theirs when they finish;
	// failed tasks keep theirs, pruned to the newest files, so that a failure
	// can still be diagnosed in full after its in-memory tail was trimmed.
	// Empty disables spilling.
	TaskLogDir string
	// MaxFinishedTasks caps how many finished tasks are kept before the
	// oldest are forgotten.
	MaxFinishedTasks int
	// LockPath is the cross-process lock held while a task of the machine of the
	// application runs, after the locks of the data directories of vfox there; an
	// empty path takes none of them.
	LockPath string

	mu       sync.Mutex
	all      *list.List // of *VfoxTask, in enqueue order
	finished Emitter[*VfoxTask]
	nextID   int
	local    *lane
	lanes    map[string]*lane
	// finalizing are closed once the finalizers that run apart have ended.
	finalizing []chan struct{}
	// clearings are the clearings whose tasks RestoreCleared and RestoreClearing put back, oldest first. Their logs
	// are kept until a later clearing of the same tasks, or the end of the queue.
	clearings []clearing
	// clearing is the number of the latest clearing.
	clearing int
}

// lane is the tasks of one environment, which run one at a time.
type lane struct {
	environment string
	cli         *vfox.Client
	// lockPath is the cross-process lock of the environment; empty for none. That
	// of the machine of the application is the LockPath of the queue.
	lockPath string
	// taken reads the value that a command takes away, once the queue holds the
	// locks and before vfox starts (see VfoxTask.Taken). The model of the
	// environment sets it; nil where there is no such read.
	taken func(context.Context, vfox.VfoxCommand) (TakenValue, error)
	// written reads what a use in a project left in its project file, once vfox succeeded and with the locks still held (see
	// VfoxTask.Wrote). The model of the environment sets it; nil where there is no such read.
	written func(context.Context, vfox.VfoxCommand) (TakenValue, error)
	// running and movesEnded are guarded by the lock of the queue.
	running *VfoxTask
	// movesEnded is how many moves of the installed versions (`vfox migrate`)
	// have ended, which only grows, also as their tasks are cleared.
	movesEnded int
}

// NewTaskQueue creates a queue on cli. A limit of zero takes the default: 2000
// log lines per running task, 500 lines kept per finished task, and 50
// finished tasks.
func NewTaskQueue(cli *vfox.Client, maxLogLines, maxFinishedTasks int) *TaskQueue {
	if maxLogLines <= 0 {
		maxLogLines = defaultMaxLogLines
	}
	if maxFinishedTasks <= 0 {
		maxFinishedTasks = defaultMaxFinishedTasks
	}
	local := &lane{environment: env.LocalID, cli: cli}
	return &TaskQueue{
		MaxLogLines: maxLogLines, MaxFinishedTasks: maxFinishedTasks,
		all: list.New(), nextID: 1, local: local, lanes: map[string]*lane{env.LocalID: local},
	}
}

// View returns the queue of an environment, whose commands run with cli, holding
// the cross-process lock at lockPath when it is set. The views of one ID share
// their tasks; the first one sets the client and the lock.
func (q *TaskQueue) View(environment string, cli *vfox.Client, lockPath string) *TaskView {
	q.mu.Lock()
	defer q.mu.Unlock()
	found, ok := q.lanes[environment]
	if !ok {
		found = &lane{environment: environment, cli: cli, lockPath: lockPath}
		q.lanes[environment] = found
	}
	return &TaskView{queue: q, lane: found}
}

// Tasks returns all known tasks, newest first.
func (q *TaskQueue) Tasks() []*VfoxTask {
	q.mu.Lock()
	defer q.mu.Unlock()
	tasks := make([]*VfoxTask, 0, q.all.Len())
	for element := q.all.Back(); element != nil; element = element.Prev() {
		tasks = append(tasks, element.Value.(*VfoxTask))
	}
	return tasks
}

// FindTask returns the task with id, including the latest clearing only when
// includeCleared says so. An Undo may still need the value that a cleared task
// took while its snack bar is open.
func (q *TaskQueue) FindTask(id int, includeCleared bool) *VfoxTask {
	q.mu.Lock()
	defer q.mu.Unlock()
	for element := q.all.Front(); element != nil; element = element.Next() {
		if task := element.Value.(*VfoxTask); task.ID == id {
			return task
		}
	}
	if includeCleared {
		for _, record := range q.clearings {
			for _, task := range record.tasks {
				if task.ID == id {
					return task
				}
			}
		}
	}
	return nil
}

// ActiveCount returns the number of queued and running tasks.
func (q *TaskQueue) ActiveCount() int {
	count := 0
	for _, task := range q.Tasks() {
		if task.Status().IsActive() {
			count++
		}
	}
	return count
}

// HasFinished reports whether any finished task can be cleared.
func (q *TaskQueue) HasFinished() bool {
	for _, task := range q.Tasks() {
		if task.over() {
			return true
		}
	}
	return false
}

// OnFinished calls listener with every task once it has finished, failed or
// been cancelled; the result stops it.
func (q *TaskQueue) OnFinished(listener func(*VfoxTask)) Unsubscribe {
	return q.finished.Listen(listener)
}

// Enqueue queues command and returns its task.
//
// If an identical command is already queued or running, and it is the last one
// that touches the same plugin, its task is returned instead of queueing the
// command twice. A command that another one on that plugin follows is queued
// again: it must run after that one, or the one that the person asked for last
// would not be the one that holds (use 20, use 22, use 20 ends with 20).
func (q *TaskQueue) Enqueue(command vfox.VfoxCommand) *VfoxTask {
	return q.EnqueueWithFinalizer(command, nil)
}

// EnqueueWithFinalizer queues command like Enqueue, and runs finalizer
// exactly once when the task is announced as finished or when the queue is
// disposed, whichever comes first.
//
// The finalizer is bound to the task before it can start, so that a task
// which finishes immediately cannot outrun the registration of the resource
// it owns. When an identical command is already queued or running, the
// existing task is returned and the finalizer runs immediately, because no
// new task takes ownership of the resource.
func (q *TaskQueue) EnqueueWithFinalizer(command vfox.VfoxCommand, finalizer func()) *VfoxTask {
	return q.enqueue(q.local, command, finalizer)
}

// Remake makes the command of a task again, with the finalizer that releases what
// it made, for a retry of that task: what a command stands on may be gone once it
// ran, as the copy of a plugin file in another environment is deleted with the
// task. It fails where it cannot be made again.
type Remake func() (vfox.VfoxCommand, func(), error)

// EnqueueWithRemake queues command like EnqueueWithFinalizer, and keeps remake
// for Retry, which makes the command again instead of running the same one.
func (q *TaskQueue) EnqueueWithRemake(command vfox.VfoxCommand, finalizer func(), remake Remake) *VfoxTask {
	return q.enqueueTask(q.local, command, finalizer, remake, nil, false, nil)
}

func (q *TaskQueue) enqueue(in *lane, command vfox.VfoxCommand, finalizer func()) *VfoxTask {
	return q.enqueueTask(in, command, finalizer, nil, nil, false, nil)
}

// enqueueTask queues command in a lane. origin is the first task of those that a
// retry made of one another, nil for the first of them; watch has the queue read
// the installed SDKs around the task (see VfoxTask.Around), which a task that an
// identical one stands for does not have: that one was queued for another reason,
// and what is read around it is not read for this one. gate, where set, says whether the task may still run once its turn comes
// (see TaskView.EnqueueGated).
func (q *TaskQueue) enqueueTask(in *lane, command vfox.VfoxCommand, finalizer func(), remake Remake, origin *VfoxTask, watch bool,
	gate func(context.Context) error,
) *VfoxTask {
	q.mu.Lock()
	// Nothing is pumped once the queue is disposed, so a task queued now would never run and never finish.
	if q.IsDisposed() {
		q.mu.Unlock()
		if finalizer != nil {
			finalizer()
		}
		return q.enqueueFailed(in, command, remake, origin, "vfox+ is closing")
	}
	if task := q.lastTouching(in, command); task != nil && sameCommand(task.Command, command) {
		q.mu.Unlock()
		if finalizer != nil {
			finalizer()
		}
		// A request without a gate is run as it asks, though the task that stands for it was queued with one.
		if gate == nil {
			task.dropGate()
		}
		return task
	}
	task := newTask(q.nextID, command, q.MaxLogLines, q.KeptLogLines, q.TaskLogDir, readsBeforeStart(command))
	task.lane, task.Environment, task.watch, task.gate = in, in.environment, watch, gate
	if finalizer != nil {
		task.finalizer = finalizer
	}
	task.remake, task.origin = remake, origin
	if remake != nil && origin == nil {
		task.origin = task
	}
	q.nextID++
	q.all.PushBack(task)
	q.trimFinishedLocked()
	q.mu.Unlock()
	q.NotifyListeners()
	q.pump()
	return task
}

// enqueueFailed adds a task that failed at once with message, as a retry that
// cannot make its command again does.
func (q *TaskQueue) enqueueFailed(in *lane, command vfox.VfoxCommand, remake Remake, origin *VfoxTask, message string) *VfoxTask {
	q.mu.Lock()
	task := newTask(q.nextID, command, q.MaxLogLines, q.KeptLogLines, q.TaskLogDir, readsBeforeStart(command))
	task.lane, task.Environment, task.remake, task.origin = in, in.environment, remake, origin
	q.nextID++
	q.all.PushBack(task)
	q.trimFinishedLocked()
	q.mu.Unlock()
	task.fail(message)
	q.announce(task)
	return task
}

// lastTouching is the last active task of a lane that touches the plugin of
// command, which is the one that its result stands on: nil where there is none.
// A command without a plugin, such as updating all of them, touches every one,
// and so is touched by every one. The caller holds the lock of the queue.
func (q *TaskQueue) lastTouching(in *lane, command vfox.VfoxCommand) *VfoxTask {
	for element := q.all.Back(); element != nil; element = element.Prev() {
		task := element.Value.(*VfoxTask)
		if task.lane != in || !task.Status().IsActive() {
			continue
		}
		if task.Command.Sdk == "" || command.Sdk == "" || strings.EqualFold(task.Command.Sdk, command.Sdk) {
			return task
		}
	}
	return nil
}

// Retry queues the command of task again, in its environment; a task that was
// queued with a Remake makes its command again (which takes a while in another
// environment than the computer, where it copies a file), and fails at once where
// it cannot. A retry that is queued or runs already is not made twice.
func (q *TaskQueue) Retry(task *VfoxTask) *VfoxTask {
	if task.remake == nil {
		return q.enqueueTask(task.lane, task.Command, nil, nil, nil, false, task.gateNow())
	}
	q.retryMu.Lock()
	defer q.retryMu.Unlock()
	if active := q.activeFrom(task.origin); active != nil {
		return active
	}
	command, finalizer, err := task.remake()
	if err != nil {
		return q.enqueueFailed(task.lane, task.Command, task.remake, task.origin, errorMessage(err))
	}
	return q.enqueueTask(task.lane, command, finalizer, task.remake, task.origin, false, nil)
}

// activeFrom is the task, queued or running, that is the first one of origin or a
// retry of it, nil if there is none.
func (q *TaskQueue) activeFrom(origin *VfoxTask) *VfoxTask {
	for _, task := range q.Tasks() {
		if task.origin == origin && task.Status().IsActive() {
			return task
		}
	}
	return nil
}

// Cancel cancels task: a queued task is dropped, a running process is
// killed, and a task that waits for the lock of another process stops waiting
// and never starts its process. A task that has finished stays as it is.
func (q *TaskQueue) Cancel(task *VfoxTask) {
	previous, process := task.cancel()
	switch previous {
	case TaskQueued:
		q.finalizeApart(task)
		q.announce(task)
	case TaskRunning:
		if process != nil {
			process.Kill()
		}
		// The task is announced as finished once the process has exited, or the
		// wait for the lock has ended, in execute. Its status already tells the
		// user interface.
		task.NotifyListeners()
		q.NotifyListeners()
	}
}

// ClearFinished takes every finished task out of the list (see FinishedAt: not
// one that was cancelled and whose process goes on), which RestoreCleared
// takes back until a later clearing of the same tasks. It returns the number of the clearing,
// which RestoreClearing takes, and 0 where there was nothing to clear.
func (q *TaskQueue) ClearFinished() int {
	number, _ := q.clearFinished(nil)
	return number
}

// ClearFinishedCount is ClearFinished, and how many tasks the clearing took out.
func (q *TaskQueue) ClearFinishedCount() (number, count int) { return q.clearFinished(nil) }

// clearFinished clears the finished tasks of a lane, or of every one for nil, and
// lets go of those that the clearing before kept. It returns the number of the
// clearing and how many tasks it took out: what the list held when it was asked,
// not what the people saw then.
func (q *TaskQueue) clearFinished(in *lane) (number, count int) {
	q.mu.Lock()
	number = 0
	var cleared []*VfoxTask
	for element := q.all.Front(); element != nil; {
		next := element.Next()
		if task := element.Value.(*VfoxTask); (in == nil || task.lane == in) && task.over() {
			cleared = append(cleared, task)
			q.all.Remove(element)
		}
		element = next
	}
	// A clearing that takes nothing leaves what the one before took to be
	// restored. A clearing of one environment forgets only the tasks of that
	// environment: those of the others are still restored by their own undo.
	if len(cleared) > 0 {
		q.forgetClearedLocked(in)
		q.clearing++
		number = q.clearing
		q.clearings = append(q.clearings, clearing{number: number, tasks: cleared})
	}
	q.mu.Unlock()
	q.NotifyListeners()
	return number, len(cleared)
}

// clearing is what one clearing took out of the list: the tasks that
// RestoreClearing puts back, until a later clearing of the same tasks.
type clearing struct {
	number int
	tasks  []*VfoxTask
}

// forgetClearedLocked lets go of the cleared tasks of lane in, or of every lane for nil: a clearing that
// comes after them takes their place. The caller holds q.mu.
func (q *TaskQueue) forgetClearedLocked(in *lane) {
	kept := q.clearings[:0]
	for _, record := range q.clearings {
		var rest []*VfoxTask
		for _, task := range record.tasks {
			if in == nil || task.lane == in {
				task.forget()
			} else {
				rest = append(rest, task)
			}
		}
		if len(rest) > 0 {
			kept = append(kept, clearing{number: record.number, tasks: rest})
		}
	}
	q.clearings = kept
}

// clearingIndex is the index of the clearing that an undo of number takes back for lane in: the one of number,
// or the latest for 0, that holds tasks of lane in. It is -1 where there is none. The caller holds q.mu.
func (q *TaskQueue) clearingIndex(in *lane, number int) int {
	for i := len(q.clearings) - 1; i >= 0; i-- {
		record := q.clearings[i]
		if number != 0 && record.number != number {
			continue
		}
		if in == nil || slices.ContainsFunc(record.tasks, func(task *VfoxTask) bool { return task.lane == in }) {
			return i
		}
		if number != 0 {
			return -1
		}
	}
	return -1
}

// RestoreCleared puts back the tasks that the latest clearing took out of the
// list, in the order that they were queued in, and returns how many.
func (q *TaskQueue) RestoreCleared() int { return q.restoreCleared(nil, 0) }

// RestoreClearing puts back the tasks that the clearing of number took out, and
// none where tasks were cleared again since, so that an undo takes back its own
// clearing alone. 0 is the latest.
func (q *TaskQueue) RestoreClearing(number int) int { return q.restoreCleared(nil, number) }

// restoreCleared puts back the cleared tasks of a lane, or of every one for nil,
// of the clearing of number, or of the latest one for 0.
func (q *TaskQueue) restoreCleared(in *lane, number int) int {
	q.mu.Lock()
	index := q.clearingIndex(in, number)
	if index < 0 {
		q.mu.Unlock()
		return 0
	}
	record := &q.clearings[index]
	var kept []*VfoxTask
	restored := 0
	for _, task := range record.tasks {
		if in != nil && task.lane != in {
			kept = append(kept, task)
			continue
		}
		restored++
		// IDs follow the order of queueing.
		element := q.all.Front()
		for element != nil && element.Value.(*VfoxTask).ID < task.ID {
			element = element.Next()
		}
		if element == nil {
			q.all.PushBack(task)
		} else {
			q.all.InsertBefore(task, element)
		}
	}
	record.tasks = kept
	if len(kept) == 0 {
		q.clearings = slices.Delete(q.clearings, index, index+1)
	}
	q.trimFinishedLocked()
	q.mu.Unlock()
	if restored > 0 {
		q.NotifyListeners()
	}
	return restored
}

// ActiveTask returns the active task of the machine of the application matching
// the given fields, if any. An empty field matches every value.
func (q *TaskQueue) ActiveTask(operation vfox.VfoxOperation, sdk, version string) *VfoxTask {
	return q.activeTask(q.local, operation, sdk, version)
}

func (q *TaskQueue) activeTask(in *lane, operation vfox.VfoxOperation, sdk, version string) *VfoxTask {
	for _, task := range q.Tasks() {
		if task.lane != in || !task.Status().IsActive() {
			continue
		}
		command := task.Command
		if operation != "" && command.Operation != operation {
			continue
		}
		if sdk != "" && command.Sdk != sdk {
			continue
		}
		if version != "" && command.Version != version {
			continue
		}
		return task
	}
	return nil
}

// pump starts the next queued task of every environment that runs none.
func (q *TaskQueue) pump() {
	q.mu.Lock()
	if q.IsDisposed() {
		q.mu.Unlock()
		return
	}
	var started []*VfoxTask
	for element := q.all.Front(); element != nil; element = element.Next() {
		// The task is running from now on, so that cancelling it before its
		// process has started kills the process once it has.
		if task := element.Value.(*VfoxTask); task.lane.running == nil && task.begin() {
			task.lane.running = task
			started = append(started, task)
		}
	}
	q.mu.Unlock()
	if len(started) == 0 {
		return
	}
	for _, task := range started {
		task.NotifyListeners()
	}
	q.NotifyListeners()
	for _, task := range started {
		go q.execute(task)
	}
}

// execute runs task to its end, then starts the next one of its environment.
func (q *TaskQueue) execute(task *VfoxTask) {
	q.run(task)
	q.announce(task)
	q.mu.Lock()
	task.lane.running = nil
	q.mu.Unlock()
	q.pump()
}

// run starts the process of task and waits for it. Whatever happens, the task
// has its final status afterwards.
func (q *TaskQueue) run(task *VfoxTask) {
	defer func() {
		if recovered := recover(); recovered != nil {
			task.fail(errorString(recovered))
		}
	}()
	// Another process may hold a lock for as long as it likes. The task waits for
	// its locks for as long as it is neither cancelled nor its queue disposed of,
	// and its command never starts without them.
	locks, err := q.lock(task)
	defer unlock(locks)
	if err != nil {
		if task.ctx.Err() != nil {
			task.abandon()
		} else {
			task.fail(errorMessage(err))
		}
		return
	}
	// The command of a task that was cancelled before this look never starts: it was
	// cancelled while the locks were being taken or, where there are none, since its
	// turn came. One that is cancelled after it, while its process is being
	// started, has the process killed below.
	if task.Status() == TaskCancelled {
		task.abandon()
		return
	}
	// Now that the locks are held and before vfox starts, read what the command
	// actually takes away: a page may still show the value from before a terminal
	// changed it, which must not be what an Undo writes back. Only the commands
	// that take a value read anything, and a cancelled task writes none.
	q.mu.Lock()
	read := task.lane.taken
	q.mu.Unlock()
	if readsBeforeStart(task.Command) {
		var value TakenValue
		var readErr error
		if read != nil {
			value, readErr = readTaken(task, read)
		}
		task.setTakenError(readErr)
		if readErr == nil && read != nil && task.Status() != TaskCancelled && !q.IsDisposed() {
			task.setTaken(value, true)
		} else {
			task.setTaken(TakenValue{}, false)
		}
		task.NotifyListeners()
		q.NotifyListeners()
		if task.Status() == TaskCancelled || q.IsDisposed() {
			task.abandon()
			return
		}
	}
	// A command that has a gate runs only where the gate still allows it, asked under the same locks.
	if gate := task.gateNow(); gate != nil {
		err := askGate(task, gate)
		if task.Status() == TaskCancelled || q.IsDisposed() {
			task.abandon()
			return
		}
		if err != nil {
			task.failCoded(errorMessage(err), errorCode(err))
			return
		}
	}
	// What a watched task changes is told by the SDKs that are there before it and after it, read under the same locks.
	if task.watch {
		before, known := readInstalled(task)
		task.setBefore(before, known)
		if task.Status() == TaskCancelled || q.IsDisposed() {
			task.abandon()
			return
		}
	}
	output := &taskOutput{task: task}
	command := task.Command
	// The command of another environment than the computer holds the locks of the
	// data directories of vfox there, which its runner takes where it can, after
	// the lock of the environment next to the settings.
	command.DataLock = task.lane != q.local && len(locks) > 0
	process, err := task.lane.cli.Start(command, output)
	if err != nil {
		task.resetTaken()
		task.fail(errorMessage(err))
		return
	}
	// Cancelled, or the queue disposed, while the process was being spawned.
	if task.attach(process) || q.IsDisposed() {
		process.Kill()
	}
	code := process.Wait()
	output.close()
	// A process that was cancelled while it waited for the locks of its
	// environment ends as a task that was cancelled while it waited for those of
	// the computer: its command never started.
	if locking, ok := process.(core.LockingProcess); ok && !locking.Started() && task.Status() == TaskCancelled {
		task.abandon()
		return
	}
	// What a use in a project left in its file is read under the same locks, as a later task may write it again, and before the
	// task says that it succeeded, so that whoever sees that it did sees what it wrote too.
	if code == 0 && command.Operation == vfox.OperationUse && command.WorkingDirectory != "" && task.Status() != TaskCancelled {
		q.mu.Lock()
		written := task.lane.written
		q.mu.Unlock()
		if written != nil {
			if value, err := readTaken(task, written); err == nil {
				task.setWrote(value.Version)
			}
		}
	}
	task.settle(code)
	// The task is announced as finished once this is done, so that whoever waits for it finds both lists.
	if task.watch && task.Status() == TaskSucceeded {
		after, known := readInstalled(task)
		task.setAfter(after, known)
	}
}

// askGate asks gate, the one of task, and gives up as soon as the task ends, as readTaken does.
func askGate(task *VfoxTask, gate func(context.Context) error) error {
	answered := make(chan error, 1)
	go func() { answered <- gate(task.ctx) }()
	select {
	case err := <-answered:
		return err
	case <-task.ctx.Done():
		return task.ctx.Err()
	}
}

// readInstalled reads the installed SDKs of the environment of task, and gives up as soon as the task is ended for good
// (the queue is disposed of): a list that could not be read is not an empty one, which the second result says.
func readInstalled(task *VfoxTask) ([]core.InstalledSdk, bool) {
	type answer struct {
		installed []core.InstalledSdk
		err       error
	}
	answered := make(chan answer, 1)
	go func() {
		installed, err := task.lane.cli.WithContext(task.ctx).InstalledSdks()
		answered <- answer{installed, err}
	}()
	select {
	case got := <-answered:
		return got.installed, got.err == nil
	case <-task.ctx.Done():
		return nil, false
	}
}

// announce tells the listeners that task has finished.
func (q *TaskQueue) announce(task *VfoxTask) {
	defer task.announced.Do(func() { close(task.done) })
	task.runFinalizer()
	// A move that was cancelled before it started moved nothing, so there is nothing to read again.
	if _, started := task.StartedAt(); started && task.Command.Operation == vfox.OperationMigrate {
		q.mu.Lock()
		task.lane.movesEnded++
		q.mu.Unlock()
	}
	task.NotifyListeners()
	if q.IsDisposed() {
		return
	}
	q.NotifyListeners()
	q.finished.Emit(task)
}

func (q *TaskQueue) trimFinishedLocked() {
	var finished []*list.Element
	for element := q.all.Front(); element != nil; element = element.Next() {
		if element.Value.(*VfoxTask).over() {
			finished = append(finished, element)
		}
	}
	for _, element := range finished[:max(0, len(finished)-q.MaxFinishedTasks)] {
		element.Value.(*VfoxTask).forget()
		q.all.Remove(element)
	}
}

// finalizeApart runs the finalizer of task without the caller waiting for it,
// such as a window that cancels a task: it may reach into another environment,
// which takes a while.
func (q *TaskQueue) finalizeApart(task *VfoxTask) {
	finalizer := task.takeFinalizer()
	if finalizer == nil {
		return
	}
	done := make(chan struct{})
	q.mu.Lock()
	q.finalizing = append(q.finalizing, done)
	q.mu.Unlock()
	go func() {
		defer close(done)
		finalizer()
	}()
}

// disposeWait is the longest that Dispose waits for the tasks to end and for the
// finalizers, so that an environment that does not answer does not keep the
// application from quitting.
const disposeWait = 10 * time.Second

// Dispose kills running processes, waits for them to end, so that what ends them
// in their environment can still reach it, and releases every resource.
func (q *TaskQueue) Dispose() {
	// The queue is marked first: a process that starts from now on is killed
	// by run, and one that runs is killed here.
	q.Notifier.Dispose()
	q.finished.Close()
	tasks := q.Tasks()
	for _, task := range tasks {
		// A task that waits for the lock of another process stops waiting: that
		// process may hold it for longer than the queue waits for the tasks.
		task.mu.Lock()
		task.finishTakenLocked(TakenValue{}, false)
		task.mu.Unlock()
		task.stop()
		if process := task.runningProcess(); process != nil {
			process.Kill()
		}
	}
	// A queued task never reaches execute, so its finalizer would never run.
	// A finalizer runs at most once, even for a task that is finishing
	// concurrently.
	for _, task := range tasks {
		q.finalizeApart(task)
	}
	q.mu.Lock()
	var waits []<-chan struct{}
	for _, in := range q.lanes {
		if in.running != nil {
			waits = append(waits, in.running.Done())
		}
	}
	for _, done := range q.finalizing {
		waits = append(waits, done)
	}
	q.finalizing = nil
	q.forgetClearedLocked(nil)
	q.clearings = nil
	q.mu.Unlock()
	late := time.After(disposeWait)
	for _, done := range waits {
		select {
		case <-done:
		case <-late:
			return
		}
	}
}

func sameCommand(a, b vfox.VfoxCommand) bool {
	if a.WorkingDirectory != b.WorkingDirectory || len(a.Arguments) != len(b.Arguments) {
		return false
	}
	for i := range a.Arguments {
		if a.Arguments[i] != b.Arguments[i] {
			return false
		}
	}
	return true
}

// errorMessage is the short description of why a command could not run.
func errorMessage(err error) string {
	var vfoxErr *vfox.VfoxError
	if errors.As(err, &vfoxErr) {
		return vfoxErr.Message
	}
	return err.Error()
}

// errorCode is the code of the reason why a command could not run, where err has one (see codedError), and empty otherwise.
func errorCode(err error) string {
	var coded codedError
	if errors.As(err, &coded) {
		return coded.code
	}
	return ""
}

func errorString(recovered interface{}) string {
	if err, ok := recovered.(error); ok {
		return err.Error()
	}
	return "unknown failure"
}
