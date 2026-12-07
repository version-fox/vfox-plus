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

package ui

import (
	"testing"

	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The decisions of the pages read the status of a task of the queue as it is: the
// state of the desktop names the states as the pages do.
func TestTheStatesOfTheTasksAreThoseOfThePages(t *testing.T) {
	for status, want := range map[state.TaskStatus]pages.Status{
		state.TaskQueued: pages.Queued, state.TaskRunning: pages.Running, state.TaskSucceeded: pages.Succeeded,
		state.TaskFailed: pages.Failed, state.TaskCancelled: pages.Cancelled,
	} {
		if got := pages.Status(status); got != want {
			t.Errorf("the state %q is %q to the pages, want %q", status, got, want)
		}
	}
}
