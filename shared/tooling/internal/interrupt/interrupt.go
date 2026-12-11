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

// Package interrupt removes what a command of vfxtool made, and puts back what it changed, also when the command is
// interrupted.
//
// A run makes what outlives it unless it is removed: processes, containers, temporary directories, the settings of a
// device. It makes each with the step that removes it (Cleanups). A run that ends, or fails, removes them as it
// returns. One that is interrupted, by a Ctrl-C (SIGINT) or by the SIGTERM that `timeout` and the cancel of a job send,
// removes them before it ends, and then ends with the status of a process that the signal ended: 128 and the number of the
// signal, 130 or 143, as a shell reports it. A second signal is not caught: it ends the process at once.
//
// An interrupted run goes on while it is cleaned up, until the process ends, which can be at any moment after the last
// step. So nothing is made once the cleanup has begun, and the cleanup waits for what is being made: what outlives the run
// is made by Make, with no cleanup between the making and the noting of its step, or by something whose step is noted
// before it makes anything (Add), waits for what it is making, and makes nothing once it has run.
package interrupt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// ErrEnding is what Make and Add say once the steps have run: nothing is made any more.
var ErrEnding = errors.New("the run is ending: nothing is made any more")

// Cleanups are the steps that remove what a run made, in the order in which it made them. The zero value has none.
type Cleanups struct {
	mu    sync.Mutex
	steps []func()
	done  bool
}

// Make makes something and notes the step that removes it, which create returns (none where it made nothing that
// outlives it), with no cleanup in between: one that comes meanwhile waits, and removes it too. Once the cleanup has run,
// nothing is made: create is not called, and Make says ErrEnding. create notes no step itself.
func (c *Cleanups) Make(create func() (remove func(), err error)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done {
		return ErrEnding
	}
	remove, err := create()
	if remove != nil {
		c.steps = append(c.steps, remove)
	}
	return err
}

// Add notes the step of what is made after it, by what makes nothing once the step has run and has the step wait for what
// it is making, as a gateway does. Once the cleanup has run, the step is not noted and does not run, and Add says
// ErrEnding: the caller makes nothing. What is made by the caller itself is for Make.
func (c *Cleanups) Add(step func()) error {
	return c.Make(func() (func(), error) { return step, nil })
}

// TempDir makes a directory in that of the temporary files, as os.MkdirTemp does, with the step that removes it and what
// is in it.
func (c *Cleanups) TempDir(pattern string) (dir string, err error) {
	err = c.Make(func() (func(), error) {
		made, err := os.MkdirTemp("", pattern)
		if err != nil {
			return nil, err
		}
		dir = made
		return func() { _ = os.RemoveAll(made) }, nil
	})
	return dir, err
}

// Run runs the steps, the last that was noted first, and only once: a second run waits until the first is done.
func (c *Cleanups) Run() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done {
		return
	}
	c.done = true
	for i := len(c.steps) - 1; i >= 0; i-- {
		c.steps[i]()
	}
	c.steps = nil
}

// Where an interrupted run says so, and how it ends: variables so that tests can see them. waiting runs before the
// goroutine that waits for a signal does, so that a test can hold it up, as a busy machine does.
var (
	output  io.Writer = os.Stderr
	exit              = os.Exit
	waiting           = func() {}
)

// Guard runs run with its cleanups, which run when it returns, and when a SIGINT or a SIGTERM interrupts it (see the
// package). name is the command of vfxtool, for what it says. Guard does not return once a signal has come: the process
// ends with the status of the signal, also where the run has failed because of it, or ends before the signal is seen.
func Guard(name string, run func(*Cleanups) error) error {
	steps := &Cleanups{}
	release := onSignal(name, steps)
	defer release()
	defer steps.Run()
	return run(steps)
}

// onSignal makes a SIGINT or a SIGTERM run the steps and end the process. release lets the signals be again; when one
// came before it, it does not return, as the process is ending.
func onSignal(name string, steps *Cleanups) (release func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	// The Ctrl-C that interrupts a run also ends what reads its output through a pipe, as `... 2>&1 | tee log` has it, and
	// Go ends a process that writes to such a pipe on its output (SIGPIPE): here at the first thing that the run says of
	// its cleanup, before it has removed anything. With the signal taken, the write fails instead, and the run goes on.
	// It is taken, not ignored, which the processes that the run starts would inherit.
	brokenPipes := make(chan os.Signal, 1)
	signal.Notify(brokenPipes, syscall.SIGPIPE)
	released := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		waiting()
		var got os.Signal
		select {
		case got = <-signals:
		case <-released:
			// A run that the signal has already failed, such as one whose children the same Ctrl-C ended, can return before
			// this goroutine has taken the signal, which is in the channel all the same: signal.Stop has delivered what came
			// before it returned. The run ends as the signal ends a process, not with its own error.
			select {
			case got = <-signals:
			default:
				return
			}
		}
		signal.Stop(signals)
		_, _ = fmt.Fprintf(output, "vfxtool %s: %v: removing what the run made, and putting back what it changed\n", name, got)
		steps.Run()
		status := 1
		if number, ok := got.(syscall.Signal); ok {
			status = 128 + int(number)
		}
		exit(status)
	}()
	return func() {
		signal.Stop(signals)
		close(released)
		<-finished
		signal.Stop(brokenPipes)
	}
}
