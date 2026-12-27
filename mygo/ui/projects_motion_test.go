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

// The projects are awake when they are touched (docs/en/dev/design-system.md#awake-on-touch): their rows come in one after the other
// as the page is shown, the tile of a project breathes while the pointer is on its row, the tile of a project that misses tools shakes
// once, the fold of the projects that are ready opens and closes on a spring, a project that is added drops into its place from the
// button that adds it, and one that is removed collapses out while the bar that undoes it comes in. The desktop draws no transition
// (Theme.Transitions, docs/en/dev/memory.md), so none of it makes a layer; and once the entrance and the tail of the tiles are over
// the window asks for nothing. The tests of the other pages let the springs jump; these let them move, and step the clock 16 ms at a
// time. The rows themselves are those of mygo/ui/pages (living_test.go there holds their mechanics); these hold the page.
//
// The page slides in as a whole when it is shown, whatever its rows do, so a row is followed from the button of the page, which
// slides with it.

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The files of the projects of the tests: Maven 3.9.16 is installed, and Go 1.27.0 and Node.js 20 are not (projectRunner).
const (
	toolsReady      = "[tools]\nmaven = \"3.9.16\"\n"
	toolsMissingOne = "[tools]\ngolang = \"1.27.0\"\n"
	toolsMissingTwo = "[tools]\ngolang = \"1.27.0\"\nnodejs = \"20\"\n"
)

// namedProject is a folder of a project called name, whose .vfox.toml holds content.
func namedProject(t *testing.T, name, content string) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, ".vfox.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return folder
}

// livingProject is a project of a test: its name, and what its .vfox.toml asks for.
type livingProject struct{ name, tools string }

// livingProjects are the projects of the tests: alpha is the first, which the page shows beside the list, and is ready, as delta and
// epsilon are; beta misses one tool and gamma two. The page has a search from the fourth project on, which comes in at once as it
// does: the tests that add a project start with four, and the one that removes one with five, so that it is not what they follow.
var livingProjects = []livingProject{
	{"alpha", toolsReady}, {"beta", toolsMissingOne}, {"gamma", toolsMissingTwo}, {"delta", toolsReady}, {"epsilon", toolsReady},
}

// suggestedProject is the folder that a development container suggests, which comes after the list, where it is says how much room
// the list takes, and which misses a tool, so that it is listed with the projects that are not ready once it is added.
const suggestedProject = "payments"

// livingApp is the application with the projects that were made, whose status vfox has said, and a folder suggested by a development
// container; its springs move unless reduced says that the desktop asks for less motion. The page of the projects is not shown yet.
func livingApp(t *testing.T, reduced bool, projects ...livingProject) *testApp {
	t.Helper()
	return livingAppOn(t, windowWidth, windowHeight, reduced, projects...)
}

// livingAppOn is livingApp in a window of width by height dp, which the budgets keep at 1280 by 800.
func livingAppOn(t *testing.T, width, height int, reduced bool, projects ...livingProject) *testApp {
	t.Helper()
	box := testsupport.NewFakeEnvironment(env.Info{
		ID: boxID, Kind: env.KindContainer, Name: "payments-api", Project: namedProject(t, suggestedProject, toolsMissingOne), Instance: "1",
	}, testsupport.FixtureRunner(), t.TempDir())
	ta := newTestAppOn(t, "linux", projectRunner(), width, height, settings.NewMemorySettingsStore(settings.DefaultSettings()), box)
	ta.start()
	<-ta.app.workspace.Discover()
	var folders []string
	for _, project := range projects {
		folder := namedProject(t, project.name, project.tools)
		if _, err := ta.app.model().Projects.Add(folder); err != nil {
			t.Fatal(err)
		}
		folders = append(folders, folder)
	}
	ta.until("what vfox says of the projects", func() bool {
		for _, folder := range folders {
			if resource := ta.app.model().Projects.Status(folder); !resource.HasValue() || resource.IsLoading() {
				return false
			}
		}
		return true
	})
	ta.settle()
	if !reduced {
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	}
	return ta
}

// showProjects presses the button of the page of the projects and lets the interface react no further than the click does: the
// rows are as the page makes them.
func (ta *testApp) showProjects() {
	ta.t.Helper()
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) { return ta.findIn(nodes, kit.RoleButton, "Projects") }) {
		ta.t.Fatalf("no button of the projects: %q", ta.texts())
	}
}

// below is where the first text that shows name is, in dp below the button that adds a project, which the page slides in with.
func (ta *testApp) below(t *testing.T, name string) float32 {
	t.Helper()
	box, ok := ta.tester.Find(name)
	if !ok {
		t.Fatalf("the window does not show %q: %q", name, ta.tester.Texts())
	}
	button, ok := ta.tester.Find("Add project")
	if !ok {
		t.Fatalf("the window does not show the button that adds a project: %q", ta.tester.Texts())
	}
	return box.Y - button.Y
}

// shifted is how far the letters of the tile of the project are from where its title starts, across: the shake pulls them to one
// side, and what the breath does leaves their middle where it is.
func (ta *testApp) shifted(t *testing.T, name string) float32 {
	t.Helper()
	letters, ok := ta.tester.Find(projectMonogram(name))
	if !ok {
		t.Fatalf("the window shows no tile of %q: %q", name, ta.tester.Texts())
	}
	title, ok := ta.tester.Find(name)
	if !ok {
		t.Fatalf("the window does not show %q: %q", name, ta.tester.Texts())
	}
	return letters.Center().X - title.X
}

// projectMonogram is what the tile of the project shows.
func projectMonogram(name string) string { return core.ProjectMonogram(name) }

// projectsRest holds the window at rest: it asks for no frames and draws none, and made no layer since the layers were counted.
func projectsRest(t *testing.T, ta *testApp, what string, layers int) {
	t.Helper()
	tester := ta.tester
	if tester.Animating() || tester.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, tester.Animating(), tester.FrameRequested())
	}
	frames := tester.Stats().Frames
	tester.Advance(time.Second)
	tester.Advance(time.Second)
	if got := tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%s: %d layers were made, and none may be: the desktop draws no transition", what, got)
	}
}

// follow draws frames, 16 ms each (Frame: Advance(16 ms) draws two) and running what the application posts, until the row of the project
// called name has been shown in frames of them once ready says that its row is made, and says where it was in each. The row is the
// title in the list (rowTitle): the title of the detail of a project has the same name, and may be drawn first under load. The first
// of the frames is the one that lays the row out, which draws nothing of it, and is left out.
func (ta *testApp) follow(t *testing.T, name string, ready func() bool, frames int) []mui.Rect {
	t.Helper()
	var path []mui.Rect
	deadline := time.Now().Add(10 * time.Second)
	for len(path) < frames+1 {
		if time.Now().After(deadline) {
			_, found := ta.tester.Find(name)
			t.Fatalf("%q was shown in %d frames of the %d that were asked for (ready %v, found now %v, on screen: %q)", name, len(path), frames, ready(), found, ta.tester.Texts())
		}
		ta.runMain()
		nodes := ta.nodes()
		time.Sleep(2 * time.Millisecond)
		if !ready() {
			continue
		}
		if box, ok := rowTitle(nodes, name); ok {
			path = append(path, box)
		}
	}
	return path[1:]
}

// rowTitle is where the title of the row of the project called name is now: the text that the list scopes to that name, as rowTexts
// has it, read from its element, which is where the row is drawn while it drops (the snapshot's Rect is its place in the layout).
func rowTitle(nodes []*kit.Node, name string) (mui.Rect, bool) {
	for _, n := range nodes {
		if n.Role == kit.RoleText && n.Text == name && n.Scope == name && n.El.Valid() {
			return n.El.Bounds(), true
		}
	}
	return mui.Rect{}, false
}

// afterTheTails is how long the page needs, once it is shown, for the entrance of its tiles, the shake of those that miss tools and the
// tail after them to be over.
const afterTheTails = time.Second + kit.AvatarEntrance + kit.DesktopTail + time.Second

// The rows of the list come in one after the other as the page is shown: each StaggerRise dp below its place, the first setting off at
// once and the next one StaggerStep after it, settling on the default spatial spring, past its place by the overshoot of that spring at
// the most; and the window makes no layer and comes to rest.
func TestTheRowsOfTheProjectsRiseOneAfterAnotherAsThePageIsShown(t *testing.T) {
	still := livingApp(t, true, livingProjects...)
	still.button("Projects")
	place := map[string]float32{"beta": still.below(t, "beta"), "gamma": still.below(t, "gamma")}

	ta := livingApp(t, false, livingProjects...)
	layers := ta.tester.Stats().Layers
	ta.showProjects()
	path := map[string][]float32{}
	for range 60 {
		for name := range place {
			path[name] = append(path[name], ta.below(t, name))
		}
		ta.tester.Frame()
	}
	set := map[string]int{}
	for name, want := range place {
		if got := path[name][0]; math.Abs(float64(got-want-kit.StaggerRise)) > 0.05 {
			t.Errorf("%s starts %.2f dp below its place, want %d", name, got-want, kit.StaggerRise)
		}
		set[name] = -1
		for f, y := range path[name] {
			if set[name] < 0 && math.Abs(float64(y-path[name][0])) > 0.05 {
				set[name] = f
			}
			if y < want-0.06*kit.StaggerRise {
				t.Errorf("%s, frame %d: %.2f dp past its place, and its spring goes %.2f", name, f, want-y, 0.06*kit.StaggerRise)
			}
		}
		if set[name] < 0 {
			t.Errorf("%s never set off", name)
		}
		if got := path[name][len(path[name])-1]; math.Abs(float64(got-want)) > 0.01 {
			t.Errorf("%s is %.3f dp from its place after 60 frames", name, got-want)
		}
	}
	if gap := set["gamma"] - set["beta"]; gap < 1 || gap > 3 {
		t.Errorf("the second row set off %d frames after the first, and rows set off %v apart (16 ms a frame)", gap, kit.StaggerStep)
	}
	ta.tester.Advance(afterTheTails)
	projectsRest(t, ta, "the rows came in", layers)
}

// Where the desktop asks for less motion the rows are in their places in the first frame, the tiles have no clock, and the window
// asks for nothing.
func TestTheRowsOfTheProjectsAreInPlaceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := livingApp(t, true, livingProjects...)
	layers := ta.tester.Stats().Layers
	ta.showProjects()
	first := map[string]float32{"beta": ta.below(t, "beta"), "gamma": ta.below(t, "gamma")}
	rest := map[string]float32{"beta": ta.shifted(t, "beta"), "gamma": ta.shifted(t, "gamma")}
	for range 120 {
		ta.tester.Frame()
		for name, want := range first {
			if got := ta.below(t, name); math.Abs(float64(got-want)) > 0.01 {
				t.Fatalf("%s moves: %.2f, from %.2f", name, got, want)
			}
			if got := ta.shifted(t, name); math.Abs(float64(got-rest[name])) > 0.01 {
				t.Fatalf("the tile of %s shakes where nothing moves: %.2f, from %.2f", name, got, rest[name])
			}
		}
	}
	projectsRest(t, ta, "nothing moves", layers)
}

// A project that misses tools shakes its tile once, after its row has settled: it is pulled to one side, to the other and back, a
// little less each time, no further than ShakeReach, and then it rests, the window asking for nothing. The tile of a project that
// misses none does not.
func TestTheTileOfAProjectThatMissesToolsShakesOnceAsThePageIsShown(t *testing.T) {
	ta := livingApp(t, false, livingProjects...)
	layers := ta.tester.Stats().Layers
	ta.showProjects()
	rest := map[string]float32{}
	for _, name := range []string{"beta", "gamma"} {
		rest[name] = ta.shifted(t, name)
	}
	type shake struct {
		first, last, flips int
		farthest           float32
		last0, sign        float32
	}
	shakes := map[string]*shake{"beta": {first: -1}, "gamma": {first: -1}}
	for f := range 200 {
		ta.tester.Frame()
		for name, sh := range shakes {
			x := ta.shifted(t, name) - rest[name]
			if math.Abs(float64(x)) > 0.02 {
				if sh.first < 0 {
					sh.first = f
				}
				sh.last = f
				sh.farthest = max(sh.farthest, float32(math.Abs(float64(x))))
				if sh.sign != 0 && (x > 0) != (sh.sign > 0) {
					sh.flips++
				}
				sh.sign = x
			}
			sh.last0 = x
		}
	}
	for name, sh := range shakes {
		if sh.first < 0 {
			t.Errorf("the tile of %s, which misses tools, did not shake", name)
			continue
		}
		if sh.farthest < 0.4*pages.ShakeReach || sh.farthest > 1.3*pages.ShakeReach {
			t.Errorf("the tile of %s was pulled %.2f dp: the shake pulls it %d dp at the most", name, sh.farthest, pages.ShakeReach)
		}
		if sh.flips < 2 {
			t.Errorf("the tile of %s crossed its place %d times in the shake: to one side, to the other and back", name, sh.flips)
		}
		// The row has settled once its spring has, and the clock of the sampling began three frames after the click.
		if began, settled := time.Duration(sh.first)*16*time.Millisecond, kit.Expressive.DefaultSpatial.SettleTime(); began+4*16*time.Millisecond < settled {
			t.Errorf("the tile of %s shook after %v, before its row had settled, which takes %v", name, began, settled)
		}
		if lasted := time.Duration(sh.last-sh.first) * 16 * time.Millisecond; lasted > 1500*time.Millisecond {
			t.Errorf("the shake of the tile of %s lasted %v", name, lasted)
		}
		if math.Abs(float64(sh.last0)) > 0.01 {
			t.Errorf("the tile of %s is %.3f dp from its place once the shake is over", name, sh.last0)
		}
	}
	ta.tester.Advance(afterTheTails)
	projectsRest(t, ta, "the shakes are over", layers)
}

// The tile of a row leans out of it while the pointer is on the row, whatever part of the row: it rises and swells, and its shadow
// grows; it rests leaning, the window asking for nothing, once the tail is over, and settles back as the pointer leaves.
func TestTheTileOfAProjectLeansWhileThePointerIsOnItsRow(t *testing.T) {
	ta := livingApp(t, false, livingProjects...)
	ta.button("Projects")
	ta.tester.Advance(afterTheTails)
	layers := ta.tester.Stats().Layers
	letters := func(name string) mui.Rect {
		box, ok := ta.tester.Find(projectMonogram(name))
		if !ok {
			t.Fatalf("no tile of %s: %q", name, ta.tester.Texts())
		}
		return box
	}
	at, other := letters("gamma"), letters("beta")
	if err := ta.tester.Hover("gamma"); err != nil {
		t.Fatal(err)
	}
	ta.tester.Advance(300 * time.Millisecond)
	if moving := letters("gamma"); moving.H < at.H*1.02 || moving.Center().Y > at.Center().Y-0.5*kit.LiftRise {
		t.Errorf("the tile did not lean out of its row: its letters are %.2f dp high at %.2f, from %.2f at %.2f", moving.H, moving.Center().Y, at.H, at.Center().Y)
	}
	ta.tester.Advance(afterTheTails)
	projectsRest(t, ta, "the pointer is on the row and the tail is over", layers)
	// It rests leaning: as high as it swells with the shape that it has, and no more than the breath adds to it.
	if rest := letters("gamma"); rest.H < at.H*(1+pages.TileLeanScale-0.01) || rest.H > at.H*(1+pages.TileLeanScale+0.01) ||
		rest.Center().Y > at.Center().Y-0.9*kit.LiftRise {
		t.Errorf("the tile that rests leaning has letters %.2f dp high at %.2f, from %.2f at %.2f", rest.H, rest.Center().Y, at.H, at.Center().Y)
	}
	if now := letters("beta"); math.Abs(float64(now.H-other.H)) > 0.01 || math.Abs(float64(now.Y-other.Y)) > 0.01 {
		t.Errorf("the tile of a row that the pointer is not on changed: %+v, from %+v", now, other)
	}
	if err := ta.tester.Hover("Add project"); err != nil {
		t.Fatal(err)
	}
	ta.tester.Advance(afterTheTails)
	if back := letters("gamma"); math.Abs(float64(back.H-at.H)) > 0.05 || math.Abs(float64(back.Y-at.Y)) > 0.05 {
		t.Errorf("the tile did not settle back as the pointer left: %+v, from %+v", back, at)
	}
	projectsRest(t, ta, "the pointer left", layers)
}

// The fold of the projects that are ready opens and closes on a spring, the folders that the development containers suggest, after it,
// following; the rows in it come and go with it; and it makes no layer.
func TestTheFoldOfTheReadyProjectsOpensAndClosesOnASpringAndMakesNoLayer(t *testing.T) {
	ta := livingApp(t, false, livingProjects...)
	ta.button("Projects")
	ta.tester.Advance(afterTheTails)
	top := func() float32 { return groupTop(ta) }
	layers := ta.tester.Stats().Layers

	closed := top()
	ta.app.pages.readyOpen.Set(true)
	ta.runMain()
	path, open := groupSteps(ta, top)
	groupWay(t, "the fold opening", path, closed, open)
	ta.mustText("delta")

	ta.app.pages.readyOpen.Set(false)
	ta.runMain()
	path, back := groupSteps(ta, top)
	groupWay(t, "the fold closing", path, open, back)
	if math.Abs(float64(back-closed)) > 0.5 {
		t.Errorf("what follows the fold is at %.1f once it closed, where it was at %.1f before it opened", back, closed)
	}
	if ta.text("delta") {
		t.Errorf("a row of the fold is still listed once the fold collapsed: %q", ta.texts())
	}
	ta.tester.Advance(afterTheTails)
	projectsRest(t, ta, "the fold closed", layers)
}

// A project that is added in the dialog of the page leaves the button that opened it and drops into its place on the default spatial
// spring, growing as it goes, past its place by the overshoot of that spring at the most; and it makes no layer.
func TestAProjectThatIsAddedDropsFromTheButtonThatAddsIt(t *testing.T) {
	ta := livingApp(t, false, livingProjects[:4]...)
	ta.button("Projects")
	ta.tester.Advance(afterTheTails)
	button, ok := ta.tester.Find("Add project")
	if !ok {
		t.Fatal("no button that adds a project")
	}
	folder := namedProject(t, "omega", toolsMissingOne)
	ta.button("Add project")
	field, ok := ta.find(kit.RoleTextField, "Project folder")
	if !ok {
		t.Fatalf("no field of the folder: %q", ta.texts())
	}
	ta.focusField(field)
	ta.tester.Command("selectAll")
	ta.tester.Type(folder)
	listed := len(ta.app.model().Projects.List())
	ta.tester.Key(0, mui.KeyEnter)
	path := ta.follow(t, "omega", func() bool { return len(ta.app.model().Projects.List()) > listed }, 80)
	dropped(t, "the added project", path, button)
	// The dialog that closes makes layers of its own (its scrim fades), which are not the row's; once it is gone the window rests.
	ta.tester.Advance(afterTheTails)
	projectsRest(t, ta, "the project dropped in", ta.tester.Stats().Layers)
}

// dropped holds the title of a row that drops from a button to its place, above or below it: it is first seen at the button, small,
// goes to its place and no further than the overshoot of the spring that takes it, and is as large as it is by the end.
func dropped(t *testing.T, what string, path []mui.Rect, button mui.Rect) {
	t.Helper()
	end := path[len(path)-1]
	way := end.Y - path[0].Y
	if math.Abs(float64(way)) < 60 {
		t.Fatalf("%s went %.1f dp, from the button to its place", what, way)
	}
	sign := float32(1)
	if way < 0 {
		sign = -1
	}
	// The first frames that are seen are already on their way: a spring covers a third of it in the first of them.
	if from := math.Abs(float64(path[0].Y - button.Center().Y)); from > 0.4*math.Abs(float64(end.Y-button.Center().Y)) {
		t.Errorf("%s is first seen at %.0f, away from the button that added it at %.0f, and its place is at %.0f", what, path[0].Y, button.Center().Y, end.Y)
	}
	for f, box := range path {
		if float64((box.Y-end.Y)*sign) > 0.04*math.Abs(float64(way)) {
			t.Errorf("%s, frame %d: at %.1f, %.1f dp past its place at %.1f", what, f, box.Y, box.Y-end.Y, end.Y)
		}
		if f > 0 && (path[f-1].Y-box.Y)*sign > 1 && (end.Y-path[f-1].Y)*sign > 1 {
			t.Errorf("%s, frame %d: went back on its way, from %.1f to %.1f", what, f, path[f-1].Y, box.Y)
		}
	}
	if path[0].W > 0.9*end.W {
		t.Errorf("the title of %s is %.1f dp wide as it leaves the button and %.1f at its place: it grows as it goes", what, path[0].W, end.W)
	}
}

// A folder that is suggested is added with its own button, and the project that it makes drops from that button.
func TestAProjectThatIsAddedFromASuggestionDropsFromItsButton(t *testing.T) {
	ta := livingApp(t, false, livingProjects[:4]...)
	ta.button("Projects")
	ta.tester.Advance(afterTheTails)
	add, ok := ta.tester.Find("Add")
	if !ok {
		t.Fatalf("no button that adds the suggested folder: %q", ta.tester.Texts())
	}
	layers := ta.tester.Stats().Layers
	// What is listed is counted before the button is pressed: the frame of the press may be the one in which the project that it adds
	// is listed, where the window draws slowly (the race detector), and then it is listed already once the press is over.
	listed := len(ta.app.model().Projects.List())
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) { return ta.findIn(nodes, kit.RoleButton, "Add") }) {
		t.Fatal("the button of the suggested folder was not pressed")
	}
	path := ta.follow(t, suggestedProject, func() bool { return len(ta.app.model().Projects.List()) > listed }, 80)
	// It leaves the button, below the list, and goes up to its place in the list, growing as it goes.
	dropped(t, "the suggested project", path, add)
	ta.tester.Advance(afterTheTails)
	projectsRest(t, ta, "the suggested project dropped in", layers)
}

// A project that is removed collapses out on the default spatial spring, the rows after it gliding up to their places, and the bar that
// undoes the removal comes in; the project that comes back, with no button to leave, rises into its place from DropRise dp below it.
// The rows make no layer.
func TestAProjectThatIsRemovedCollapsesOutAndOneThatComesBackRises(t *testing.T) {
	ta := livingApp(t, false, livingProjects...)
	ta.button("Projects")
	ta.tester.Advance(afterTheTails)
	top := func() float32 { return groupTop(ta) }
	layers := ta.tester.Stats().Layers
	listed := ta.app.model().Projects.List()
	if len(listed) < 3 || listed[1].Name() != "beta" {
		t.Fatalf("the projects are not those of the test: %v", listed)
	}
	beta := listed[1]
	before, place := top(), ta.below(t, "beta")
	ta.app.removeProject(ta.app.model(), state.ProjectRef{Path: beta.Path})
	ta.runMain()
	path, after := groupSteps(ta, top)
	groupWay(t, "the project going", path, before, after)
	if _, shown := ta.tester.Find("beta"); shown {
		t.Errorf("the project that was removed is still shown once it collapsed: %q", ta.tester.Texts())
	}
	ta.mustText("Undo")
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) { return ta.findIn(nodes, kit.RoleButton, "Undo") }) {
		t.Fatal("no Undo")
	}
	var rise []float32
	for _, box := range ta.follow(t, "beta", func() bool { return len(ta.app.model().Projects.List()) == len(listed) }, 60) {
		button, _ := ta.tester.Find("Add project")
		rise = append(rise, box.Y-button.Y-place)
	}
	for f, y := range rise {
		// The room that it grows into, which is nothing as it begins, leaves its content a few dp low (5 dp, measured) besides.
		if y > pages.DropRise+6 || y < -1 {
			t.Errorf("frame %d: the project that came back is %.1f dp below its place: it rises from %d dp below it", f, y, pages.DropRise)
		}
	}
	if rise[0] < 0.4*pages.DropRise {
		t.Errorf("the project that came back is first seen %.1f dp below its place: it rises from %d dp below", rise[0], pages.DropRise)
	}
	_, back := groupSteps(ta, top)
	if math.Abs(float64(back-before)) > 0.5 {
		t.Errorf("what follows the list is at %.1f once the project is back, where it was at %.1f before it was removed", back, before)
	}
	ta.tester.Advance(afterTheTails)
	projectsRest(t, ta, "the project is back", layers)
}
