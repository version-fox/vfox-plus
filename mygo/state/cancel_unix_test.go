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

package state_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// A plugin whose PreInstall runs a build, as the hook of a plugin may, is cancelled:
// the build ends with vfox, and the next task of the environment starts at once,
// instead of when the build has ended. The vfox of the test is a script that starts
// such a build, whose process it records.
func TestCancellingATaskEndsWhatItStartedAndLetsTheNextOneRun(t *testing.T) {
	directory := t.TempDir()
	executable := filepath.Join(directory, "vfox")
	script := "#!/bin/sh\necho building\nsleep 61 &\necho $! > \"$VFOX_PLUS_TEST_DIRECTORY/$3.pid\"\nwait\necho built\n"
	if err := os.WriteFile(executable, []byte(script), 0o700); err != nil { //nolint:gosec // The vfox of the test.
		t.Fatal(err)
	}
	config := vfox.DefaultLaunchConfig()
	config.Executable, config.NeutralDirectory, config.OS = executable, directory, runtime.GOOS
	config.BaseEnvironment = map[string]string{"PATH": os.Getenv("PATH"), "VFOX_PLUS_TEST_DIRECTORY": directory}
	cli := vfox.NewClient(core.OsProcessRunner{}, config)
	queue := state.NewTaskQueue(cli, 0, 0)
	t.Cleanup(queue.Dispose)

	first := queue.Enqueue(mustCommand(cli.Install("slowsdk", "1.0.0")))
	second := queue.Enqueue(mustCommand(cli.Install("slowsdk", "2.0.0")))
	pidFile := filepath.Join(directory, "slowsdk@1.0.0.pid")
	var build int
	waitFor(t, "the build to start", func() bool {
		content, err := os.ReadFile(pidFile) //nolint:gosec // The file of the test.
		if err != nil {
			return false
		}
		build, err = strconv.Atoi(strings.TrimSpace(string(content)))
		return err == nil
	})
	if status := second.Status(); status != state.TaskQueued {
		t.Fatalf("the second task is %s while the first runs", status)
	}

	queue.Cancel(first)
	select {
	case <-first.Done():
	case <-time.After(4 * time.Second):
		t.Fatal("the cancelled task does not end until its build does")
	}
	if first.Status() != state.TaskCancelled {
		t.Errorf("the first task is %s", first.Status())
	}
	// Nothing of what it started runs on, and the next task has started.
	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(build, 0) == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if syscall.Kill(build, 0) == nil {
		_ = syscall.Kill(build, syscall.SIGKILL)
		t.Errorf("the build %d still runs", build)
	}
	waitFor(t, "the second task to start", func() bool { return second.Status() == state.TaskRunning })
	queue.Cancel(second)
	select {
	case <-second.Done():
	case <-time.After(4 * time.Second):
		t.Fatal("the second task does not end")
	}
}
