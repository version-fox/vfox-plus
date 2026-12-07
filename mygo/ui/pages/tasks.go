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

// What the pages say of a task of the queue of the computer, in the words of the web
// interface (progressText of mygo/web/src/task-text.ts).

import "math"

// TaskInfo is what the pages say of a task: what it does, where, how far it has come,
// and why it failed.
type TaskInfo struct {
	Task
	// Title says what it does, as the list of the tasks names it: "Install nodejs@24.11.0".
	Title string
	// Place names its environment on a computer that has more than one, and is empty on
	// a computer that has only its own.
	Place string
	// Progress is how far its download has come, from 0 to 1, and negative where it does
	// not say.
	Progress float64
	// Error is what vfox said of a failure, empty where it said nothing.
	Error string
}

// Doing says how a task that waits or runs stands, as the dock of the tasks says it:
// that it waits for its turn (taskStatusQueued), how far its download has come
// (taskDownloading), or that it runs (taskRunning).
func (t TaskInfo) Doing(text Text) string {
	switch {
	case t.Status == Queued:
		return text("taskStatusQueued")
	case t.Progress >= 0:
		return text("taskDownloading", "percent", int(math.Round(t.Progress*100)))
	}
	return text("taskRunning")
}
