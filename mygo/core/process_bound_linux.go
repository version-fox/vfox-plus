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

//go:build linux

package core

import (
	"os/exec"
	"runtime"
	"syscall"
)

// startBound has the kernel send SIGKILL to the process when the thread that started it ends, which is when the application
// ends, however it ends. The signal comes with the end of the thread and not of the process, which a thread of Go meets only
// when a goroutine that locked it ends (golang/go#27505): so a goroutine that holds its thread starts the process and then waits
// for it, and the thread is there for as long as the process is.
func startBound(cmd *exec.Cmd) (*BoundProcess, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
	started := make(chan error, 1)
	ended := make(chan struct{})
	var result error
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		started <- nil
		result = cmd.Wait()
		close(ended)
	}()
	if err := <-started; err != nil {
		return nil, err
	}
	return &BoundProcess{wait: func() error {
		<-ended
		return result
	}}, nil
}
