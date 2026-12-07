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

package gatewaycheck

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// A run makes what outlives it unless it is removed: the application and its sandbox, the container of the gateway
// and its volume, or the program of the gateway, and a temporary directory. A run that ends, or fails, removes them as
// it returns. One that is interrupted, by a Ctrl-C (SIGINT) or by the SIGTERM that `timeout` and the cancel of a job
// send, removes them before it ends, and then ends with the status of a process that the signal ended: 128 and the
// number of the signal, 130 or 143, as a shell reports it.

// cleanups are the steps that remove what a run made, in the order in which it made them.
type cleanups struct {
	mu    sync.Mutex
	steps []func()
	done  bool
}

// add adds a step. A step that comes once the cleanup has run, as the application that a scenario starts in the middle
// of an interrupted run does, runs at once.
func (c *cleanups) add(step func()) {
	c.mu.Lock()
	if c.done {
		c.mu.Unlock()
		step()
		return
	}
	c.steps = append(c.steps, step)
	c.mu.Unlock()
}

// run runs the steps, the last that was added first, and only once: a second run waits until the first is done.
func (c *cleanups) run() {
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

// Where an interrupted run says so, and how it ends: variables so that tests can see them.
var (
	interruptions io.Writer = os.Stderr
	exitProcess             = os.Exit
)

// guarded runs a run with its cleanups: when it returns, and when a SIGINT or a SIGTERM interrupts it.
func guarded(name string, run func(*cleanups) error) error {
	steps := &cleanups{}
	release := onInterrupt(name, steps)
	defer release()
	defer steps.run()
	return run(steps)
}

// onInterrupt makes a SIGINT or a SIGTERM run the cleanups and end the process, with 128 and the number of the signal.
// A second signal is not caught: it ends the process at once, as it would without this. release lets the signals be
// again; when one came before it, it does not return, as the process is ending.
func onInterrupt(name string, steps *cleanups) (release func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	released := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case got := <-signals:
			signal.Stop(signals)
			_, _ = fmt.Fprintf(interruptions, "vfxtool %s: %v: removing what the run made\n", name, got)
			steps.run()
			status := 1
			if number, ok := got.(syscall.Signal); ok {
				status = 128 + int(number)
			}
			exitProcess(status)
		case <-released:
		}
	}()
	return func() {
		signal.Stop(signals)
		close(released)
		<-finished
	}
}
