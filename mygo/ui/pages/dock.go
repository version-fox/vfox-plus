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

package pages

// The dock of the tasks (docs/en/dev/ui-spec.md#task-dock): which task of the queue of
// the computer it shows.

// Status is how a task stands. The state of the desktop and the remote protocol name
// the states alike.
type Status string

// The states of a task.
const (
	Queued    Status = "queued"
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
)

// Task is what the decisions read of a task of the queue of the computer.
type Task struct {
	// ID numbers the task in the queue of its computer, which counts up with each task
	// that it queues: of two tasks, the newer one has the greater ID.
	ID int
	// Status is how it stands.
	Status Status
}

// Dock is what the dock of the tasks shows: a task of the queue, of the type that the
// caller reads, and how many others run and wait.
type Dock[T any] struct {
	// Task is the newest task that runs, else the first that waits, else the newest
	// failure that the person has not seen.
	Task T
	// Failed says that Task is that failure.
	Failed bool
	// Running counts the tasks that run besides Task, and Queued those that wait
	// besides it.
	Running, Queued int
}

// DockOf decides what the dock shows of tasks, in any order, whose ID and status task
// says: the newest task that runs; where none runs, the first that waits, which is the
// next to run; and where none waits either, the newest failure that unseen says the
// person has not seen. It reports false when there is nothing to show. It reads each
// task once, and asks unseen only of a failure that is newer than the one it has.
func DockOf[T any](tasks []T, task func(T) Task, unseen func(T) bool) (Dock[T], bool) {
	running, waiting, failed := -1, -1, -1
	var runningID, waitingID, failedID int
	runs, queued := 0, 0
	for i, each := range tasks {
		about := task(each)
		switch about.Status {
		case Running:
			runs++
			if running < 0 || about.ID > runningID {
				running, runningID = i, about.ID
			}
		case Queued:
			queued++
			if waiting < 0 || about.ID < waitingID {
				waiting, waitingID = i, about.ID
			}
		case Failed:
			if (failed < 0 || about.ID > failedID) && unseen(each) {
				failed, failedID = i, about.ID
			}
		}
	}
	switch {
	case running >= 0:
		return Dock[T]{Task: tasks[running], Running: runs - 1, Queued: queued}, true
	case waiting >= 0:
		return Dock[T]{Task: tasks[waiting], Queued: queued - 1}, true
	case failed >= 0:
		return Dock[T]{Task: tasks[failed], Failed: true}, true
	}
	return Dock[T]{}, false
}
