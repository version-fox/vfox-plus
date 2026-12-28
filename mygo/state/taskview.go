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
	"slices"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// TaskView is the queue of one environment: its tasks run one at a time, beside
// those of the others (see TaskQueue.View).
type TaskView struct {
	queue *TaskQueue
	lane  *lane
}

// SetTakenReader sets how the tasks of the environment read the value that
// their commands take away, which the queue calls after it has taken the locks
// and before vfox starts (see VfoxTask.Taken). A task that was cancelled or
// whose queue was disposed of before the read ends writes nothing.
func (v *TaskView) SetTakenReader(read func(context.Context, vfox.VfoxCommand) (TakenValue, error)) {
	v.queue.mu.Lock()
	v.lane.taken = read
	v.queue.mu.Unlock()
}

// SetWrittenReader sets how the tasks of the environment read what a use in a project left in its project file, which the queue
// calls once vfox succeeded, with its locks held (see VfoxTask.Wrote).
func (v *TaskView) SetWrittenReader(read func(context.Context, vfox.VfoxCommand) (TakenValue, error)) {
	v.queue.mu.Lock()
	v.lane.written = read
	v.queue.mu.Unlock()
}

// Tasks returns the tasks of the environment, newest first.
func (v *TaskView) Tasks() []*VfoxTask {
	return slices.DeleteFunc(v.queue.Tasks(), func(task *VfoxTask) bool { return task.lane != v.lane })
}

// FindTask returns the task of this environment, including the latest clearing
// only when includeCleared says so.
func (v *TaskView) FindTask(id int, includeCleared bool) *VfoxTask {
	task := v.queue.FindTask(id, includeCleared)
	if task == nil || task.lane != v.lane {
		return nil
	}
	return task
}

// ActiveCount returns the number of queued and running tasks of the
// environment.
func (v *TaskView) ActiveCount() int {
	count := 0
	for _, task := range v.Tasks() {
		if task.Status().IsActive() {
			count++
		}
	}
	return count
}

// Enqueue queues command and returns its task, or the task of an identical
// command that is already queued or running in the environment.
func (v *TaskView) Enqueue(command vfox.VfoxCommand) *VfoxTask {
	return v.queue.enqueue(v.lane, command, nil)
}

// EnqueueWithFinalizer queues command like Enqueue, with a finalizer (see
// TaskQueue.EnqueueWithFinalizer).
func (v *TaskView) EnqueueWithFinalizer(command vfox.VfoxCommand, finalizer func()) *VfoxTask {
	return v.queue.enqueue(v.lane, command, finalizer)
}

// EnqueueWithRemake queues command like Enqueue, with a finalizer and a way to make
// the command again for a retry (see TaskQueue.EnqueueWithRemake).
func (v *TaskView) EnqueueWithRemake(command vfox.VfoxCommand, finalizer func(), remake Remake) *VfoxTask {
	return v.queue.enqueueTask(v.lane, command, finalizer, remake, nil, false, nil)
}

// EnqueueWatched queues command like Enqueue, and has the queue read the installed SDKs of the environment just before it
// starts and just after it succeeded, with its locks held (see VfoxTask.Around): what an installation or the addition of a
// plugin changed, which the undo of a plan takes back and nothing else. An identical command that is queued already stands
// for this one, as for Enqueue, and has nothing read around it.
func (v *TaskView) EnqueueWatched(command vfox.VfoxCommand) *VfoxTask {
	return v.queue.enqueueTask(v.lane, command, nil, nil, nil, true, nil)
}

// EnqueueGated queues command like Enqueue, and has the queue ask gate just before the command starts, with its locks held: where
// gate fails, the task fails with its error and nothing runs. A retry of the task asks again. An identical command that is queued
// already stands for this one, as for Enqueue, and is not asked; and one that is queued with a gate, and is asked for again
// without, is not asked either.
func (v *TaskView) EnqueueGated(command vfox.VfoxCommand, gate func(context.Context) error) *VfoxTask {
	return v.queue.enqueueTask(v.lane, command, nil, nil, nil, false, gate)
}

// ActiveTask returns the active task of the environment matching the given
// fields, if any. An empty field matches every value.
func (v *TaskView) ActiveTask(operation vfox.VfoxOperation, sdk, version string) *VfoxTask {
	return v.queue.activeTask(v.lane, operation, sdk, version)
}

// MovesEnded is how many moves of the installed versions of the environment have
// ended, which only grows, also as their tasks are cleared.
func (v *TaskView) MovesEnded() int {
	v.queue.mu.Lock()
	defer v.queue.mu.Unlock()
	return v.lane.movesEnded
}

// HasFinished reports whether any finished task of the environment can be
// cleared.
func (v *TaskView) HasFinished() bool {
	return slices.ContainsFunc(v.Tasks(), (*VfoxTask).over)
}

// ClearFinished clears every finished task of the environment (see
// TaskQueue.ClearFinished).
func (v *TaskView) ClearFinished() int {
	number, _ := v.queue.clearFinished(v.lane)
	return number
}

// ClearFinishedCount is ClearFinished, and how many tasks the clearing took out.
func (v *TaskView) ClearFinishedCount() (number, count int) { return v.queue.clearFinished(v.lane) }

// RestoreCleared puts back the tasks of the environment that the latest
// clearing took out, and returns how many.
func (v *TaskView) RestoreCleared() int { return v.queue.restoreCleared(v.lane, 0) }

// RestoreClearing puts back the tasks of the environment that the clearing of
// number took out (see TaskQueue.RestoreClearing).
func (v *TaskView) RestoreClearing(number int) int { return v.queue.restoreCleared(v.lane, number) }

// Retry queues the command of task again, in its environment.
func (v *TaskView) Retry(task *VfoxTask) *VfoxTask { return v.queue.Retry(task) }

// Cancel cancels task.
func (v *TaskView) Cancel(task *VfoxTask) { v.queue.Cancel(task) }

// AddListener calls listener after every change of the queue, of any
// environment.
func (v *TaskView) AddListener(listener func()) Unsubscribe { return v.queue.AddListener(listener) }

// OnFinished calls listener with every task of the environment once it has
// finished, failed or been cancelled; the result stops it.
func (v *TaskView) OnFinished(listener func(*VfoxTask)) Unsubscribe {
	return v.queue.OnFinished(func(task *VfoxTask) {
		if task.lane == v.lane {
			listener(task)
		}
	})
}
