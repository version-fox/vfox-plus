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

//go:build !linux && !windows

package core

import "os/exec"

// startBound starts cmd as any other process. macOS, which the application compiles for and is not released for, has no parent
// death signal and nothing like a job, and a process that watches its parent from outside would need a helper process of its
// own to do it. The process ends when the application stops it, and not when the application is killed or crashes.
func startBound(cmd *exec.Cmd) (*BoundProcess, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &BoundProcess{wait: cmd.Wait}, nil
}
