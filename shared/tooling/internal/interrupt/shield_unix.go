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

package interrupt

import (
	"os/exec"
	"syscall"
)

// Shield has cmd run in a process group of its own, so that a Ctrl-C, which a terminal sends to every process of the
// group of vfxtool, does not end it. A command that makes or changes something whose cleanup needs what it says, such as
// the daemon that dbus-launch leaves, the container that docker run makes or a setting of a phone that adb changes, ends
// by itself, and the run that is interrupted then removes or puts back what it did. cmd must not read from the terminal.
func Shield(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}
