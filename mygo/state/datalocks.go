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

package state

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// lock takes the cross-process locks of task, one after the other, each with the
// context of the task, so that cancelling the task ends the wait for any of them:
// on the computer, the lock of each data directory of vfox that the command may
// change, and then, on every environment, the lock of the environment next to the
// settings. The data directories are locked in one order (see
// core.LockDataDirectories), whatever vfox keeps in each, so that two tasks do not
// wait for each other, even where the VFOX_HOME of one is the storage.sdkPath of
// the other. A vfox-plus from before the locks of the data directories, which
// takes the lock next to the settings only, still waits for one that holds it, as
// it waits for it. A task of another environment holds the lock of that
// environment next to the settings here, and then those of its data directories
// there, which the runner of the environment takes as it starts the command, where
// the environment has flock(1) (see core.ProcessOptions.DataLock): in the same
// order.
//
// It returns the locks that it holds, also where it fails: with the error of the
// context of the task where that ended, or where the lock next to the settings
// cannot be taken. A data directory that cannot be locked, such as one that the
// user may neither read nor make a file beside, is not locked: the log of the
// task and that of the application say so, and the command runs all the same.
func (q *TaskQueue) lock(task *VfoxTask) ([]*core.ProcessLock, error) {
	lockPath := task.lane.lockPath
	if task.lane == q.local {
		lockPath = q.LockPath
	}
	if lockPath == "" {
		return nil, nil
	}
	var held []*core.ProcessLock
	if task.lane == q.local {
		for _, directory := range dataDirectories(task.ctx, task.lane.cli) {
			held = append(held, core.NewDataDirectoryLock(directory.path, directory.inside))
		}
		err := core.LockDataDirectories(task.ctx, held, func(directory string, err error) {
			log.Printf("not locking the vfox data directory %s for a task: %v", directory, err)
			task.note(unlockedNote(directory, err))
		})
		if err != nil {
			return nil, err
		}
	}
	lock := core.NewProcessLock(lockPath)
	if err := lock.LockContext(task.ctx); err != nil {
		return held, err
	}
	return append(held, lock), nil
}

// unlock releases locks in the reverse order of their taking.
func unlock(locks []*core.ProcessLock) {
	for i := len(locks) - 1; i >= 0; i-- {
		locks[i].Unlock()
	}
}

// unlockedNote is what the log of a task says of a data directory that it did not
// lock, why if err tells it.
func unlockedNote(directory string, err error) string {
	note := "vfox+ did not lock " + directory
	if err != nil {
		note += fmt.Sprintf(" (%v)", err)
	}
	return note + ", so this task does not wait for other processes that change it."
}

// dataDirectory is a data directory of vfox that a task of the computer locks.
type dataDirectory struct {
	path string
	// inside reports a folder of vfox, the one in the home or VFOX_HOME, which
	// holds a lock inside as well (see core.NewDataDirectoryLock). The folder of
	// storage.sdkPath holds installations alone: nothing is made in it, and the
	// file beside it is locked.
	inside bool
}

// dataDirectories are the data directories of the vfox of cli on the computer
// (see vfox.DataDirectories) that are there, each once, even where two paths name
// it, as a link does. One that is not there has nothing in it yet that a command
// could break: vfox makes it.
func dataDirectories(ctx context.Context, cli *vfox.Client) []dataDirectory {
	config := cli.LaunchConfig()
	environment := vfox.VfoxEnvironment(config, false)
	if core.HomeDirectory(config.OS, environment) == "" {
		// vfox does not run without a home folder.
		return nil
	}
	// A vfox that cannot say its storage.sdkPath, such as one that is not there,
	// will not run the command of the task either: the task goes on without that
	// lock. The question ends with the task, whose context ctx is, so that
	// cancelling it, or quitting, does not wait for a vfox that does not answer.
	storage, err := cli.WithContext(ctx).StoragePath()
	if err != nil {
		storage = ""
	}
	own := vfox.DataDirectories(config.OS, environment, "")
	var installations os.FileInfo
	if filepath.IsAbs(storage) {
		if info, err := os.Stat(storage); err == nil {
			installations = info
		}
	}
	var found []dataDirectory
	var seen []os.FileInfo
	for _, directory := range vfox.DataDirectories(config.OS, environment, storage) {
		info, err := os.Stat(directory)
		if err != nil || !info.IsDir() {
			continue
		}
		if slices.ContainsFunc(seen, func(other os.FileInfo) bool { return os.SameFile(info, other) }) {
			continue
		}
		inside := slices.Contains(own, directory) && (installations == nil || !os.SameFile(info, installations))
		found = append(found, dataDirectory{path: directory, inside: inside})
		seen = append(seen, info)
	}
	return found
}
