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

// The groups come and go on a spring, as the rows of a list do: the section of the groups under the projects grows in as the first
// group is made and collapses out as the last one goes, a group in it does the same, and so do the projects of the dialog of a group
// and the line that says there are none (kit.CollapseRoom and kit.CollapseRows, docs/en/dev/design-system.md#motion). The desktop
// draws no transition (Theme.Transitions, docs/en/dev/memory.md), so none of it makes a layer. The tests of the other pages let the
// springs jump; these let them move, and step the clock 16 ms at a time.
//
// What moves is the room that a part takes, which what follows it shows: the registry has where each widget was laid out, and what
// the part clips is not in it. So each test names a part that comes after the one that changes, and follows that.

import (
	"context"
	"math"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// suggestedHeader is the title of the folders that the development containers suggest, which come after the groups on the page of the
// projects: where it is says how much room the groups take.
const suggestedHeader = "Found in development containers"

// groupsApp is the application on the page of the projects, with one project listed and a folder that a development container
// suggests (which comes after the groups), and its springs moving unless reduced says that the desktop asks for less motion.
func groupsApp(t *testing.T, reduced bool) *testApp {
	t.Helper()
	box := testsupport.NewFakeEnvironment(env.Info{
		ID: boxID, Kind: env.KindContainer, Name: "payments-api", Project: projectFolder(t, ""), Instance: "1",
	}, testsupport.FixtureRunner(), t.TempDir())
	ta := newTestAppOn(t, "linux", projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()), box)
	ta.start()
	<-ta.app.workspace.Discover()
	if _, err := ta.app.model().Projects.Add(projectFolder(t, "")); err != nil {
		t.Fatal(err)
	}
	if !reduced {
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	}
	ta.button("Projects")
	ta.mustText(suggestedHeader)
	return ta
}

// groupTop is where the title of the suggested folders is, in dp from the top of the window, or -1 where the frame has none.
func groupTop(ta *testApp) float32 {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.Text == suggestedHeader {
			return n.Rect.Y
		}
	}
	return -1
}

// groupSteps steps the clock 16 ms at a time, as what a change did takes its way, and says where the part that follows it is in each
// frame, and where it is once the springs have come to rest.
func groupSteps(ta *testApp, top func() float32) (path []float32, end float32) {
	for range 60 {
		ta.tester.Advance(16 * time.Millisecond)
		path = append(path, top())
	}
	ta.tester.Advance(2 * time.Second)
	return path, top()
}

// groupWay holds a part that follows a change to its way from where it was to where it ends: in no frame outside it, nearer to its end
// from one frame to the next, seen between its places in more than one frame, and in its place by the end of the frames.
func groupWay(t *testing.T, what string, path []float32, from, end float32) {
	t.Helper()
	if math.Abs(float64(end-from)) < 20 {
		t.Fatalf("%s: the part that follows is at %.1f, from %.1f: it did not move with the change", what, end, from)
	}
	low, high := min(from, end)-0.5, max(from, end)+0.5
	way := float32(1)
	if end < from {
		way = -1
	}
	between := 0
	for i, y := range path {
		if y < low || y > high {
			t.Errorf("%s, frame %d: the part that follows is at %.1f, outside its way from %.1f to %.1f", what, i, y, from, end)
		}
		if (y-from)*way > 0.5 && (end-y)*way > 0.5 {
			between++
		}
		if i > 0 && (y-path[i-1])*way < -0.5 {
			t.Errorf("%s, frame %d: the part that follows went back, from %.1f to %.1f", what, i, path[i-1], y)
		}
	}
	if between < 2 {
		t.Errorf("%s: the part that follows was seen between its places in %d frames only: %.1f", what, between, path)
	}
	if got := path[len(path)-1]; math.Abs(float64(got-end)) > 0.01 {
		t.Errorf("%s: the part that follows is at %.2f after 60 frames, and at %.2f once the springs came to rest", what, got, end)
	}
}

// groupRest holds the window at rest: it asks for no frames, and draws none, and made no layer since layers were counted.
func groupRest(t *testing.T, ta *testApp, layers int) {
	t.Helper()
	tester := ta.tester
	if tester.Animating() || tester.FrameRequested() {
		t.Errorf("the groups are in their places and the window still asks for frames (animating %v, frame requested %v)", tester.Animating(), tester.FrameRequested())
	}
	frames := tester.Stats().Frames
	tester.Advance(time.Second)
	tester.Advance(time.Second)
	if got := tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the groups were in their places", got)
	}
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the groups made %d layers, and none may be made: the desktop draws no transition", got)
	}
}

// The section of the groups grows in under the projects as the first group is made, and what follows it moves down with it; a second
// group grows in as a row of it; one that is deleted collapses out; and the section collapses out as the last group goes.
func TestTheGroupsOfTheProjectsGrowInAndCollapseOutOnASpringAndMakeNoLayer(t *testing.T) {
	ta := groupsApp(t, false)
	model := ta.app.model()
	top := func() float32 { return groupTop(ta) }
	layers := ta.tester.Stats().Layers

	none := top()
	_ = model.CreateGroup("web")
	ta.runMain()
	path, one := groupSteps(ta, top)
	groupWay(t, "the first group", path, none, one)
	ta.mustText("Groups")
	ta.mustText("web")

	_ = model.CreateGroup("api")
	ta.runMain()
	path, two := groupSteps(ta, top)
	groupWay(t, "a second group", path, one, two)
	ta.mustText("api")

	_, _ = model.DeleteGroup("api")
	ta.runMain()
	path, back := groupSteps(ta, top)
	groupWay(t, "the second group going", path, two, back)
	if math.Abs(float64(back-one)) > 0.5 {
		t.Errorf("what follows the groups is at %.1f once the second went, where it was at %.1f with the first alone", back, one)
	}
	if ta.text("api") {
		t.Errorf("the second group is still listed once it collapsed out: %q", ta.texts())
	}

	_, _ = model.DeleteGroup("web")
	ta.runMain()
	path, gone := groupSteps(ta, top)
	groupWay(t, "the last group going", path, back, gone)
	if math.Abs(float64(gone-none)) > 0.5 {
		t.Errorf("what follows the groups is at %.1f once the last went, where it was at %.1f before any was made", gone, none)
	}
	if ta.text("Groups") || ta.text("web") {
		t.Errorf("the section of the groups is still there once it collapsed out: %q", ta.texts())
	}
	groupRest(t, ta, layers)
}

// A window that was made with groups has them in place: they do not grow in as the page arrives as a whole. Its rows come in on their
// pose (projects_motion_test.go), which moves no layout, and the window rests once the rows have settled and the tiles have breathed
// for their tail.
func TestTheGroupsThatTheProjectsAreMadeWithAreInPlace(t *testing.T) {
	box := testsupport.NewFakeEnvironment(env.Info{
		ID: boxID, Kind: env.KindContainer, Name: "payments-api", Project: projectFolder(t, ""), Instance: "1",
	}, testsupport.FixtureRunner(), t.TempDir())
	ta := newTestAppOn(t, "linux", projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()), box)
	ta.start()
	<-ta.app.workspace.Discover()
	model := ta.app.model()
	if _, err := model.Projects.Add(projectFolder(t, "")); err != nil {
		t.Fatal(err)
	}
	_ = model.CreateGroup("web")
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	ta.runMain()
	ta.button("Projects")
	ta.mustText("web")
	first := groupTop(ta)
	ta.tester.Frame()
	if got := groupTop(ta); math.Abs(float64(got-first)) > 0.01 {
		t.Errorf("a group that the page was made with moves in the layout: %.1f, from %.1f", got, first)
	}
	// The entrance burst of the tiles and the tail after it (kit.AvatarEntrance, kit.DesktopTail) are over after 3 s; the rows settled
	// within 1.4 s.
	ta.tester.Advance(kit.AvatarEntrance + kit.DesktopTail + time.Second)
	if got := groupTop(ta); math.Abs(float64(got-first)) > 0.01 || ta.tester.Animating() || ta.tester.FrameRequested() {
		t.Errorf("the groups that the page was made with are not at rest: %.1f, from %.1f (animating %v, frame requested %v)",
			got, first, ta.tester.Animating(), ta.tester.FrameRequested())
	}
}

// groupDialog opens the dialog of the group web, which keeps a version of nodejs (which comes after its projects: where it is says how
// much room they take), over the page of the projects with one listed.
func groupDialog(t *testing.T, reduced bool) (ta *testApp, listed string) {
	t.Helper()
	ta = newTestApp(t, projectRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	listed = projectFolder(t, "")
	model := ta.app.model()
	if _, err := model.Projects.Add(listed); err != nil {
		t.Fatal(err)
	}
	_ = model.CreateGroup("web")
	// A group with no project keeps the version, and queues no task.
	if _, err := model.UseInGroup(context.Background(), "web", "nodejs", "24.11.1"); err != nil {
		t.Fatal(err)
	}
	if !reduced {
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	}
	ta.button("Projects")
	ta.click(kit.RoleListItem, "web")
	ta.mustText("No projects yet.")
	return ta, listed
}

// versionTop is where the version that the group keeps is in the dialog, or -1 where the dialog has none.
func versionTop(ta *testApp) float32 {
	if n, ok := ta.findIn(ta.nodes(), kit.RoleListItem, "nodejs"); ok {
		return n.Rect.Y
	}
	return -1
}

// A project that joins the group grows in as a row, and the line that said there were none collapses out as it does; one that leaves
// collapses out, and the line grows back in. What follows them, the versions of the group, moves with the room that they take.
func TestTheProjectsOfAGroupGrowInAndCollapseOutAsTheyJoinAndLeave(t *testing.T) {
	ta, listed := groupDialog(t, false)
	model := ta.app.model()
	top := func() float32 { return versionTop(ta) }
	layers := ta.tester.Stats().Layers

	none := top()
	if none < 0 {
		t.Fatalf("the dialog does not show the version that the group keeps: %q", ta.texts())
	}
	if _, err := model.AddToGroup("web", listed); err != nil {
		t.Fatal(err)
	}
	ta.runMain()
	path, one := groupSteps(ta, top)
	groupWay(t, "a project joining", path, none, one)
	if ta.text("No projects yet.") {
		t.Errorf("the line that says there are no projects is still there once the first joined: %q", ta.texts())
	}
	// The page behind the dialog lists the project too: its row in the dialog is the one that findIn finds.
	if _, ok := ta.findIn(ta.nodes(), kit.RoleListItem, "my-app"); !ok {
		t.Errorf("the project is not listed in the dialog once it joined: %q", ta.texts())
	}

	if _, err := model.RemoveFromGroup(listed); err != nil {
		t.Fatal(err)
	}
	ta.runMain()
	path, back := groupSteps(ta, top)
	groupWay(t, "a project leaving", path, one, back)
	if math.Abs(float64(back-none)) > 0.5 {
		t.Errorf("the version is at %.1f once the project left, where it was at %.1f before it joined", back, none)
	}
	ta.mustText("No projects yet.")
	if _, ok := ta.findIn(ta.nodes(), kit.RoleListItem, "my-app"); ok {
		t.Errorf("the project is still listed in the dialog once it collapsed out: %q", ta.texts())
	}
	groupRest(t, ta, layers)
}

// Where the desktop asks for less motion the groups come and go at once: in the first frame after the change, and not in the ones after.
func TestTheGroupsComeAndGoAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	t.Run("the section of the groups", func(t *testing.T) {
		ta := groupsApp(t, true)
		model := ta.app.model()
		none := groupTop(ta)
		_ = model.CreateGroup("web")
		ta.runMain()
		ta.tester.Advance(16 * time.Millisecond)
		first := groupTop(ta)
		ta.tester.Advance(2 * time.Second)
		if rest := groupTop(ta); first < none+20 || math.Abs(float64(first-rest)) > 0.01 {
			t.Errorf("what follows the groups is at %.1f in the first frame after the first group, from %.1f, and at %.1f at rest: it moved where nothing moves", first, none, rest)
		}
		_, _ = model.DeleteGroup("web")
		ta.runMain()
		ta.tester.Advance(16 * time.Millisecond)
		if got := groupTop(ta); math.Abs(float64(got-none)) > 0.01 || ta.text("Groups") {
			t.Errorf("what follows the groups is at %.1f in the first frame after the last went, want %.1f, with %q", got, none, ta.texts())
		}
		if ta.tester.Animating() || ta.tester.FrameRequested() {
			t.Errorf("the window asks for frames where nothing moves (animating %v, frame requested %v)", ta.tester.Animating(), ta.tester.FrameRequested())
		}
	})
	t.Run("the projects of a group", func(t *testing.T) {
		ta, listed := groupDialog(t, true)
		model := ta.app.model()
		none := versionTop(ta)
		if _, err := model.AddToGroup("web", listed); err != nil {
			t.Fatal(err)
		}
		ta.runMain()
		ta.tester.Advance(16 * time.Millisecond)
		first := versionTop(ta)
		if ta.text("No projects yet.") {
			t.Errorf("the line that says there are no projects is still there in the first frame after a project joined: %q", ta.texts())
		}
		ta.tester.Advance(2 * time.Second)
		if rest := versionTop(ta); first < none+20 || math.Abs(float64(first-rest)) > 0.01 {
			t.Errorf("the version is at %.1f in the first frame after a project joined, from %.1f, and at %.1f at rest: it moved where nothing moves", first, none, rest)
		}
	})
}
