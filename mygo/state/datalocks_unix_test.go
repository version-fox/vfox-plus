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
	"syscall"
	"testing"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// inode is the number by which the tasks order the data directories of one file
// system.
func inode(t *testing.T, path string) uint64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return uint64(info.Sys().(*syscall.Stat_t).Ino) //nolint:unconvert,forcetypeassert // The type differs by system.
}

// Two instances whose configurations cross, the VFOX_HOME of one being the
// storage.sdkPath of the other, take the data directories in one order, that of
// what they are: neither holds a folder while it waits for one that comes before
// it, and so they never wait for each other.
func TestInstancesWhoseFoldersCrossLockThemInOneOrder(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	if inode(t, second) < inode(t, first) {
		first, second = second, first
	}
	type instance struct {
		queue  *state.TaskQueue
		runner *testsupport.FakeProcessRunner
		task   *state.VfoxTask
	}
	var instances []*instance
	holder := core.NewDataDirectoryLock(first, false)
	if err := holder.Lock(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(holder.Unlock)
	// {VFOX_HOME, storage.sdkPath}, in a home of its own each.
	for _, folders := range [][2]string{{first, second}, {second, first}} {
		home, _ := dataHome(t)
		runner := testsupport.NewFakeProcessRunner()
		runner.On("config storage.sdkPath", core.ProcessOutput{Stdout: folders[1] + "\n"})
		cli := dataClient(runner, home, map[string]string{"VFOX_HOME": folders[0]})
		queue := state.NewTaskQueue(cli, 3, 2)
		t.Cleanup(queue.Dispose)
		queue.LockPath = filepath.Join(t.TempDir(), "tasks.lock")
		instances = append(instances, &instance{queue: queue, runner: runner, task: queue.Enqueue(mustCommand(cli.Install("nodejs", "24")))})
	}
	for _, one := range instances {
		waitFor(t, "the question of storage.sdkPath", func() bool { return len(one.runner.Calls("config")) == 1 })
	}
	time.Sleep(expectedHeld)
	if heldBy(t, core.NewDataDirectoryLock(second, false), expectedFree) {
		t.Fatal("a task holds the second folder while it waits for the first")
	}
	for _, one := range instances {
		if got := one.runner.Calls("install"); len(got) != 0 {
			t.Fatalf("a command started while the first folder is locked: %v", got)
		}
	}
	holder.Unlock()
	waitFor(t, "both tasks to succeed", func() bool {
		return instances[0].task.Status() == state.TaskSucceeded && instances[1].task.Status() == state.TaskSucceeded
	})
}
