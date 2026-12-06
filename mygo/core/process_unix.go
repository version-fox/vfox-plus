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

//go:build !windows

package core

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// HideConsole does nothing: only Windows opens a console window for a child.
func HideConsole(*exec.Cmd) {}

// newSession has cmd start in a session of its own (see
// ProcessOptions.NewSession).
func newSession(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// killGrace is how long the processes of a tree may take to end once they were
// asked to, before they are killed; reapGrace is how much longer a killed tree is
// waited for, as for a process in the middle of a write to a disk. Tests shorten
// them.
var (
	killGrace = 5 * time.Second
	reapGrace = 2 * time.Second
)

// processTree is the group of processes that a child leads, in a session of its
// own: every process that it starts joins it, unless it leaves it.
type processTree struct {
	group int

	mu sync.Mutex
	// killed is when the tree was asked to end, zero before.
	killed     time.Time
	escalation *time.Timer
	// done is set once the child and its output are done with: the group is not
	// signalled any more, as its number may become that of another.
	done bool
}

// startProcess starts cmd; where tree is set, at the head of a group of processes
// of its own, which its kill ends as a whole. A session of its own also takes it
// off the terminal of the application, where nothing that it runs can wait for an
// answer.
func startProcess(cmd *exec.Cmd, tree bool) (*processTree, error) {
	if !tree {
		return nil, cmd.Start()
	}
	newSession(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &processTree{group: cmd.Process.Pid}, nil
}

// kill asks every process of the tree to end with SIGTERM, so that vfox can clean
// up, and kills what is left of it after killGrace. It reports whether there is a
// tree.
func (t *processTree) kill() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.done || !t.killed.IsZero() {
		return true
	}
	t.killed = time.Now()
	_ = t.signal(syscall.SIGTERM)
	// A process that is stopped takes no signal until it goes on.
	_ = t.signal(syscall.SIGCONT)
	t.escalation = time.AfterFunc(killGrace, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if !t.done {
			_ = t.signal(syscall.SIGKILL)
		}
	})
	return true
}

// signal sends a signal to every process of the group; zero only asks whether
// there is one, and fails without.
func (t *processTree) signal(signal syscall.Signal) error { return syscall.Kill(-t.group, signal) }

// close is called once the child has ended and its output was read. A tree that
// was asked to end is waited for until its group is empty: what it started has
// ended only then.
func (t *processTree) close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	killed := t.killed
	t.mu.Unlock()
	if !killed.IsZero() {
		for deadline := killed.Add(killGrace + reapGrace); t.signal(0) == nil && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.done = true
	if t.escalation != nil {
		t.escalation.Stop()
	}
}

// killProcess asks a process without a tree to terminate with SIGTERM, so that
// it can clean up (see docs/en/dev/vfox-cli-contract.md#cancelling).
func killProcess(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}
}

// platformExitCode maps an ExitError to an exit code. A process killed by a
// signal has a negative status, which the task queue treats as a failure.
func platformExitCode(exit *exec.ExitError) int {
	if status, ok := exit.Sys().(syscall.WaitStatus); ok {
		if status.Signaled() {
			return -int(status.Signal())
		}
		return status.ExitStatus()
	}
	return 1
}
