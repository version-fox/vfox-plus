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

package core

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ProcessOutput is everything a finished process wrote, and how it exited.
type ProcessOutput struct {
	// The exit code. Zero means success.
	ExitCode int
	// Everything written to standard output, decoded as UTF-8.
	Stdout string
	// Everything written to standard error, decoded as UTF-8.
	Stderr string
}

// ProcessOptions is where and how a child process runs.
type ProcessOptions struct {
	// The working directory of the child.
	WorkingDirectory string
	// The complete environment of the child: the environment of the
	// application is not inherited implicitly, so that callers can remove
	// variables as well as add them.
	Environment map[string]string
	// Input is written to the standard input of the child, which is closed
	// after it; nil closes it at once.
	Input []byte
	// Stdin, when set, is the standard input of a started child instead of
	// Input: the read end of a pipe whose write end the caller holds, and closes
	// to end the input. The caller closes Stdin itself once Start returned.
	Stdin *os.File
	// Tree has the Kill of a started child end every process that it started too,
	// such as a build that a plugin of vfox runs, or the ssh of a jump host that
	// ssh starts, which would else run on. On Windows they are held in a job, and
	// ended at once. Elsewhere the child leads a session of its own, without the
	// terminal of the application (as with NewSession): its group of processes is
	// asked to end with SIGTERM, and what is left of it after a grace is killed.
	// A process that leaves the job or the group is not ended. For Run it changes
	// nothing.
	Tree bool
	// NewSession, elsewhere than Windows, starts a started child in a session of
	// its own, which has no terminal: a child that would ask in the terminal of
	// the application, as an ssh older than 8.4 does, asks where its environment
	// says instead. The signals of that terminal reach it no more. On Windows,
	// and for Run, it changes nothing. A Tree has a session of its own anyway.
	NewSession bool
	// Context, when set, ends the command that Run waits for once it is done: the
	// child and everything that it started are ended as a Tree is (asked to end
	// first, killed after the grace), Run waits for them, and returns the error of
	// the context with what the command had written. A context that is done before
	// the command starts has it not start. It changes nothing for Start, whose
	// process Kill ends. A runner that cannot end its commands ignores it.
	Context context.Context
	// DataLock has the runner of another environment than the computer hold the
	// locks of the data directories of vfox there (see NewDataDirectoryLock)
	// while a started child, which is vfox, runs, where the environment has
	// flock(1): the child starts once it holds them (see package env,
	// LockingProcess and UnlockedListener). The runner of the computer leaves the
	// locks to its caller, the task queue, which takes them before it starts the
	// child.
	DataLock bool
}

// ProcessListener receives the output of a started process while it runs.
type ProcessListener interface {
	// Stdout receives a chunk of raw standard output.
	Stdout(chunk []byte)
	// Stderr receives a chunk of raw standard error.
	Stderr(chunk []byte)
}

// UnlockedListener is a ProcessListener that is told, apart from the output, of
// each data directory of vfox that the runner of another environment did not
// lock for the process (see ProcessOptions.DataLock), such as one whose lock its
// user may not open.
type UnlockedListener interface {
	ProcessListener
	// Unlocked receives the directory, a path of the environment.
	Unlocked(directory string)
}

// LockingProcess is a RunningProcess that holds the locks of the data
// directories of vfox in its environment before its command starts (see
// ProcessOptions.DataLock).
type LockingProcess interface {
	RunningProcess
	// Started reports whether the command started: once the locks were taken, or
	// given up where they could not be. A process that ended before has not.
	Started() bool
}

// RunningProcess is a child process whose output is consumed while it runs.
type RunningProcess interface {
	// Wait returns the exit code once the process has ended and every chunk
	// of its output was delivered to the listener, and, where it was killed with
	// what it started (see ProcessOptions.Tree), once that has ended too. A
	// process that the child left running and that holds its output open is
	// listened to for a few seconds more only.
	Wait() int
	// Kill asks the process to terminate with `SIGTERM`.
	Kill()
}

// ProcessRunner spawns child processes.
//
// The application never spawns processes directly, which keeps the vfox
// client testable with a fake runner and lets the commands run elsewhere (see
// package env). Standard input is closed after the Input of the options, at
// once without any: nothing else is ever written to the child, and an open
// stdin would make an unexpected interactive prompt wait forever. Only a
// caller that gives a Stdin of its own holds it open.
type ProcessRunner interface {
	// Run executes `executable` to completion and collects its output.
	//
	// It returns a *ProcessStartError if the executable cannot be started.
	Run(executable string, args []string, options ProcessOptions) (ProcessOutput, error)
	// Start launches `executable` and returns as soon as it runs.
	//
	// It returns a *ProcessStartError if the executable cannot be started.
	Start(executable string, args []string, options ProcessOptions, listener ProcessListener) (RunningProcess, error)
}

// ProcessStartError reports that an executable could not be started, for
// example because it is missing.
type ProcessStartError struct {
	// The path or name that could not be executed.
	Executable string
	Err        error
}

// Error is the message of the operating system, which names the executable.
func (e *ProcessStartError) Error() string { return e.Err.Error() }

func (e *ProcessStartError) Unwrap() error { return e.Err }

// OsProcessRunner is the ProcessRunner of the desktop, on os/exec.
type OsProcessRunner struct{}

func command(executable string, args []string, options ProcessOptions) *exec.Cmd {
	cmd := exec.Command(executable, args...) //nolint:gosec // Running vfox is the purpose; there is no shell.
	cmd.Dir = options.WorkingDirectory
	cmd.Env = EnvironmentList(runtime.GOOS, options.Environment)
	// Only the Input is ever written to the child; see ProcessRunner.
	switch {
	case options.Stdin != nil:
		cmd.Stdin = options.Stdin
	case options.Input != nil:
		cmd.Stdin = bytes.NewReader(options.Input)
	}
	HideConsole(cmd)
	// A process that the child started and left running, such as a daemon of a
	// plugin, may hold its output open for good.
	cmd.WaitDelay = outputGrace
	return cmd
}

// outputGrace is how long the output of a process is still read once it has ended
// while a process that it started holds it open; tests shorten it.
var outputGrace = 5 * time.Second

// Run implements ProcessRunner.
func (OsProcessRunner) Run(executable string, args []string, options ProcessOptions) (ProcessOutput, error) {
	if options.Context != nil {
		return runUntilDone(options.Context, executable, args, options)
	}
	cmd := command(executable, args, options)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return ProcessOutput{}, &ProcessStartError{Executable: executable, Err: err}
	}
	err := cmd.Wait()
	return ProcessOutput{
		ExitCode: exitCode(err),
		// Malformed bytes are replaced, as with a UTF-8 decoder.
		Stdout: strings.ToValidUTF8(stdout.String(), "\uFFFD"),
		Stderr: strings.ToValidUTF8(stderr.String(), "\uFFFD"),
	}, nil
}

// runUntilDone is Run for a command that ends when ctx is done (see
// ProcessOptions.Context). The child leads a tree of processes, as one that is
// started with Tree does, so that what it starts ends with it.
func runUntilDone(ctx context.Context, executable string, args []string, options ProcessOptions) (ProcessOutput, error) {
	if err := ctx.Err(); err != nil {
		return ProcessOutput{}, err
	}
	cmd := command(executable, args, options)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	tree, err := startProcess(cmd, true)
	if err != nil {
		return ProcessOutput{}, &ProcessStartError{Executable: executable, Err: err}
	}
	process := &osRunningProcess{cmd: cmd, tree: tree, done: make(chan int, 1)}
	go process.wait()
	exited := make(chan int, 1)
	go func() { exited <- process.Wait() }()
	// What the command wrote, once it has ended and writes no more.
	output := func(code int) ProcessOutput {
		return ProcessOutput{
			ExitCode: code,
			Stdout:   strings.ToValidUTF8(stdout.String(), "�"),
			Stderr:   strings.ToValidUTF8(stderr.String(), "�"),
		}
	}
	select {
	case code := <-exited:
		return output(code), nil
	case <-ctx.Done():
	}
	// A command that ended as the context did has answered.
	select {
	case code := <-exited:
		return output(code), nil
	default:
	}
	process.Kill()
	return output(<-exited), ctx.Err()
}

// Start implements ProcessRunner.
func (OsProcessRunner) Start(executable string, args []string, options ProcessOptions, listener ProcessListener) (RunningProcess, error) {
	cmd := command(executable, args, options)
	if options.NewSession {
		newSession(cmd)
	}
	// exec copies the output to the listener, and gives up on it after the
	// outputGrace once the child has ended.
	cmd.Stdout = &delivery{listener.Stdout}
	cmd.Stderr = &delivery{listener.Stderr}
	tree, err := startProcess(cmd, options.Tree)
	if err != nil {
		return nil, &ProcessStartError{Executable: executable, Err: err}
	}
	process := &osRunningProcess{cmd: cmd, tree: tree, done: make(chan int, 1)}
	go process.wait()
	return process, nil
}

// delivery hands what a stream of a process says to a listener, which keeps each
// chunk, while exec reuses the buffer that it reads into.
type delivery struct{ deliver func([]byte) }

// Write implements io.Writer.
func (d *delivery) Write(chunk []byte) (int, error) {
	d.deliver(bytes.Clone(chunk))
	return len(chunk), nil
}

type osRunningProcess struct {
	cmd *exec.Cmd
	// tree, when set, holds the processes that the child started too.
	tree     *processTree
	killOnce sync.Once
	waitOnce sync.Once
	code     int
	done     chan int
}

// wait waits for the child and its output to end, and for the tree of one that
// was killed.
func (p *osRunningProcess) wait() {
	err := p.cmd.Wait()
	p.tree.close()
	p.done <- exitCode(err)
}

// Wait implements RunningProcess.
func (p *osRunningProcess) Wait() int {
	p.waitOnce.Do(func() { p.code = <-p.done })
	return p.code
}

// Kill implements RunningProcess.
//
// On Unix the process is asked to terminate with SIGTERM, so that vfox can
// clean up; on Windows it is killed, which vfox treats like an interrupted
// install (see docs/en/dev/vfox-cli-contract.md#cancelling). Either way, every
// process that it started goes with it where the options count them (see
// ProcessOptions.Tree).
func (p *osRunningProcess) Kill() {
	p.killOnce.Do(func() {
		if !p.tree.kill() {
			killProcess(p.cmd)
		}
	})
}

// exitCode maps the result of Wait to an exit code. A process killed by a
// signal has a negative status, which is a failure like any other non-zero
// code.
func exitCode(err error) int {
	// ErrWaitDelay says that the child ended successfully, and left a process
	// behind that holds its output open.
	if err == nil || errors.Is(err, exec.ErrWaitDelay) {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return platformExitCode(exit)
	}
	return 1
}
