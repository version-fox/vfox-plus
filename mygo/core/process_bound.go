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

import "os/exec"

// BoundProcess is a process that the system ends when the application that started it ends, where the system can: see
// StartBound.
type BoundProcess struct {
	wait func() error
}

// StartBound starts cmd, which the caller made as for exec.Cmd.Start, so that the system ends the process when the application
// ends, whether the application quits, is killed or crashes, with no chance to clean up after itself. It is for a program that
// must not outlive the application, such as the tunnel that publishes the server for other devices: a process that nothing ends
// goes on serving what the application served, to whoever listens on the port next.
//
//   - On Linux the kernel sends the process SIGKILL when the thread that started it ends. Go ends a thread only when a goroutine
//     that locked it ends, so one goroutine, which holds its thread, starts the process and waits for it. A program that has
//     file capabilities or is set-user-ID is not sent the signal: the kernel clears it when such a program is executed.
//   - On Windows the process runs in a job that ends every process in it once the last handle to the job is closed, which the
//     system does for the handles of a process that ends. The processes of the tasks run in jobs too, which leave them alone
//     (see ProcessOptions.Tree).
//   - Elsewhere, such as on macOS, no system call ends a process with its parent, and the process is started as any other: it
//     ends when the application stops it, and not when the application is killed.
//
// On Linux and on Windows a process that the system fails to bind is not left to run unbound: the start fails and nothing
// runs. The caller calls Wait of the result in the place of cmd.Wait. cmd.Process is set once StartBound returns.
func StartBound(cmd *exec.Cmd) (*BoundProcess, error) { return startBound(cmd) }

// Wait waits for the process to end and for what it wrote to be copied, as exec.Cmd.Wait does, and lets go of what binds it to
// the application. It is called once.
func (p *BoundProcess) Wait() error { return p.wait() }
