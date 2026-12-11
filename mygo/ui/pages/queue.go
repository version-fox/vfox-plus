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

// Queue is the queue of the tasks of the computer whose pages show, as the dock of the
// tasks (TaskDock) reads it and acts on it: the state of the application on the
// desktop, and on the phone the tasks that the computer lists. Its tasks are of the type
// T in which the application reads them.
type Queue[T any] interface {
	// Tasks are the tasks of the queue, in any order.
	Tasks() []T
	// Task is what the decision of the dock (DockOf) reads of a task.
	Task(T) Task
	// About is what the dock says of the task that it shows.
	About(T) TaskInfo
	// Unseen reports whether the person has not seen the failure of a task.
	Unseen(T) bool
	// Cancel cancels a task that waits or runs.
	Cancel(T)
	// SeeFailures takes every failure that there is as seen: the person dismissed it.
	SeeFailures()
	// OpenTasks shows the list of the tasks.
	OpenTasks()
}

// Showing is what the dock shows of the tasks of queue (DockOf), and whether it shows
// something: a page whose dock says that a task failed need not say it again.
func Showing[T any](queue Queue[T]) (Dock[T], bool) {
	return DockOf(queue.Tasks(), queue.Task, queue.Unseen)
}
