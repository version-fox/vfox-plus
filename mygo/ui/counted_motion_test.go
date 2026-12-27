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

// The number of the projects that are ready, in the row that folds them, rolls as another project is ready while the page is watched
// (docs/en/dev/design-system.md#the-primitives-of-motion), and the row is said whole.

import (
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// folds says whether the page has the row that folds the ready projects, as the name that it has says it: the row is said whole to what
// reads the page, whatever its number is made of.
func (ta *testApp) folds(name string) bool {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleListItem && n.Name == name {
			return true
		}
	}
	return false
}

func TestTheNumberOfTheReadyProjectsRollsAsAnotherIsReady(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "moving"
		if reduced {
			name = "still"
		}
		t.Run(name, func(t *testing.T) {
			ta := livingApp(t, reduced, livingProjects...)
			ta.button("Projects")
			// The badge of the overview counts the notices of the projects, which are read 100 ms of real time after the last of their
			// sources changed (state.noticeSettle): the number that it pulses to then would wake the window in the middle of a check that
			// the window rests, which has nothing to do with the number of the fold.
			ta.noticesKnown()
			ta.tester.Advance(afterTheTails)
			// The row is named by the whole of its title, which is one text that rolls its number (ListItemSpec.TitleCount).
			fold := countedControl{name: "the row that folds the ready projects", role: kit.RoleListItem}
			if !ta.folds("3 ready") {
				t.Fatalf("the fold does not say how many projects are ready: %q", ta.texts())
			}
			fold.says(t, ta, "3 ready", "3")
			if ta.tester.Animating() || ta.tester.FrameRequested() {
				t.Fatalf("the page is not at rest before the change")
			}
			folder := namedProject(t, "zeta", toolsReady)
			if _, err := ta.app.model().Projects.Add(folder); err != nil {
				t.Fatal(err)
			}
			ta.until("what vfox says of the new project", func() bool {
				ta.runMain()
				ta.tester.Frame()
				return ta.folds("4 ready")
			})
			rolled := false
			for range 40 {
				ta.tester.Frame()
				rolled = rolled || ta.tester.Animating() || ta.tester.FrameRequested()
			}
			if reduced && rolled {
				t.Errorf("the number rolled where the desktop asks for less motion")
			}
			if !reduced && !rolled {
				t.Errorf("the number of the ready projects changed and did not roll")
			}
			// What vfox says of a new project comes in while the page is watched, and a project that is still being read may tell of what
			// it misses a moment later, which the notices read 100 ms of real time after that: the window is at rest only once no project
			// is loading and the notices have read what they know, which noticesKnown has them do now. It comes after the frames above,
			// which measure the roll, as settling there would finish the roll before they count it.
			ta.until("the projects to finish loading", func() bool {
				for _, ref := range ta.app.model().Projects.List() {
					if ta.app.model().Projects.Status(ref.Path).IsLoading() {
						return false
					}
				}
				return true
			})
			ta.noticesKnown()
			ta.tester.Advance(afterTheTails)
			if !ta.folds("4 ready") {
				t.Errorf("the fold does not say 4 ready once the number rolled: %q", ta.texts())
			}
			fold.says(t, ta, "4 ready", "4")
			if ta.tester.Animating() || ta.tester.FrameRequested() {
				t.Errorf("the page asks for frames after the number rolled")
			}
			frames := ta.tester.Stats().Frames
			ta.tester.Advance(time.Minute)
			if got := ta.tester.Stats().Frames - frames; got != 0 {
				t.Errorf("%d frames were drawn at rest", got)
			}
		})
	}
}
