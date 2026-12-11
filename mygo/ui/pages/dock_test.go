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

import (
	"slices"
	"testing"
)

// dockTask is a task of a caller, which the dock gives back as it is.
type dockTask struct {
	id     int
	status Status
}

func aboutDockTask(t *dockTask) Task { return Task{ID: t.id, Status: t.status} }

func TestTheDockShowsTheNewestRunningTaskElseTheFirstThatWaitsElseTheNewestUnseenFailure(t *testing.T) {
	all := func(*dockTask) bool { return true }
	none := func(*dockTask) bool { return false }
	cases := []struct {
		name            string
		tasks           []dockTask
		unseen          func(*dockTask) bool
		want            int
		failed          bool
		running, queued int
		shown           bool
	}{
		{name: "nothing", unseen: all},
		{name: "what ended well", tasks: []dockTask{{1, Succeeded}, {2, Cancelled}}, unseen: all},
		{
			name:   "the newest running task before those that wait and a failure",
			tasks:  []dockTask{{4, Queued}, {3, Running}, {2, Failed}, {5, Queued}, {6, Running}},
			unseen: all, want: 6, running: 1, queued: 2, shown: true,
		},
		{
			name:   "the first that waits, which is not among those behind it",
			tasks:  []dockTask{{8, Queued}, {7, Queued}, {2, Failed}},
			unseen: all, want: 7, queued: 1, shown: true,
		},
		{
			name:   "the newest failure",
			tasks:  []dockTask{{2, Failed}, {9, Failed}, {5, Failed}, {10, Succeeded}},
			unseen: all, want: 9, failed: true, shown: true,
		},
		{name: "failures that were seen", tasks: []dockTask{{2, Failed}}, unseen: none},
		{
			name:   "the newest failure that was not seen",
			tasks:  []dockTask{{2, Failed}, {9, Failed}},
			unseen: func(task *dockTask) bool { return task.id == 2 }, want: 2, failed: true, shown: true,
		},
	}
	for _, tc := range cases {
		// The desktop reads its queue newest first, and the phone as the computer lists it:
		// the order is not what decides.
		orders := map[string][]dockTask{"as listed": tc.tasks, "reversed": slices.Clone(tc.tasks)}
		slices.Reverse(orders["reversed"])
		for order, tasks := range orders {
			pointers := make([]*dockTask, len(tasks))
			for i := range tasks {
				pointers[i] = &tasks[i]
			}
			got, shown := DockOf(pointers, aboutDockTask, tc.unseen)
			id := 0
			if got.Task != nil {
				id = got.Task.id
				if !slices.Contains(pointers, got.Task) {
					t.Errorf("%s, %s: the dock shows a task that is not the caller's: %p", tc.name, order, got.Task)
				}
			}
			if shown != tc.shown || id != tc.want || got.Failed != tc.failed || got.Running != tc.running || got.Queued != tc.queued {
				t.Errorf("%s, %s: the dock shows task %d (failed %v, %d running, %d queued, shown %v), want %d (failed %v, %d running, %d queued, shown %v)",
					tc.name, order, id, got.Failed, got.Running, got.Queued, shown, tc.want, tc.failed, tc.running, tc.queued, tc.shown)
			}
		}
	}
}

// A task of the desktop is read under a lock, and its status may change while the
// dock decides: each is read once, so that one decision sees one status of it, and the
// memory of the failures that were seen is asked only of those that could be shown.
func TestTheDockReadsEachTaskOnce(t *testing.T) {
	tasks := []*dockTask{{3, Failed}, {1, Failed}, {2, Succeeded}, {4, Failed}}
	reads := map[int]int{}
	var asked []int
	_, shown := DockOf(tasks,
		func(task *dockTask) Task { reads[task.id]++; return aboutDockTask(task) },
		func(task *dockTask) bool { asked = append(asked, task.id); return task.id != 4 })
	if !shown {
		t.Fatal("the dock shows nothing of three failures")
	}
	for _, task := range tasks {
		if reads[task.id] != 1 {
			t.Errorf("task %d was read %d times", task.id, reads[task.id])
		}
	}
	// 1 is older than 3, which is not seen: whether 1 was seen does not matter.
	if want := []int{3, 4}; !slices.Equal(asked, want) {
		t.Errorf("the dock asked whether %v were seen, want %v", asked, want)
	}
}
