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

package screens

// The projects tab is awake when it is touched (docs/en/dev/design-system.md#awake-on-touch), as the desktop's page of them is: its rows
// come in one after the other as the data arrives, the tile of a project that misses tools shakes once, a folder that is added drops
// into the list from the button that added it, a project that is removed collapses out and one that an undo puts back rises into its
// place; and once the entrance and the tail of a finger (3 s) are over the window asks for nothing. The phone draws no transition
// (Theme.Transitions), so none of it makes a layer. The tests step the clock one frame, 16 ms, at a time (Frame: Advance(16 ms) draws
// two) and read where the parts are as they show.

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// projectsMotion is the window of a phone paired with the fake computer of the projects, on the projects tab, whose springs move unless
// reduced says that the phone asks for less motion.
func projectsMotion(t *testing.T, reduced bool) (*Root, *ui.Tester, *sdkFake) {
	t.Helper()
	fake := projectFake(t)
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabProjects)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{ReduceMotion: reduced, Preferences: ui.Preferences{ReduceMotion: reduced, TextScale: 1}})
	return root, tt, fake
}

// below is where the first text that shows name is, in dp below the button that adds a project, which the tab does not move.
func below(t *testing.T, tt *ui.Tester, name string) float32 {
	t.Helper()
	box, ok := tt.Find(name)
	if !ok {
		t.Fatalf("the window does not show %q: %q", name, tt.Texts())
	}
	button, ok := tt.Find("Add project")
	if !ok {
		t.Fatalf("the window does not show the button that adds a project: %q", tt.Texts())
	}
	return box.Y - button.Y
}

// untilShown draws frames, with a moment between them for the computer to answer, until the frame shows name: the frame in which the
// rows are made, whose animations have not begun.
func untilShown(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if _, ok := tt.Find(name); ok {
			if _, ok := tt.Find("Add project"); ok {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the window does not show %q; the frame shows %q", name, tt.Texts())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// shifted is how far the letters of the tile of the project are from where its title starts, across: the shake pulls them to one side.
func shifted(t *testing.T, tt *ui.Tester, name string) float32 {
	t.Helper()
	letters, ok := tt.Find(core.ProjectMonogram(name))
	if !ok {
		t.Fatalf("the window shows no tile of %q: %q", name, tt.Texts())
	}
	title, ok := tt.Find(name)
	if !ok {
		t.Fatalf("the window does not show %q: %q", name, tt.Texts())
	}
	return letters.Center().X - title.X
}

// hold asks that the window rests: no frame is asked for or drawn, and no layer was made since the layers were counted.
func hold(t *testing.T, tt *ui.Tester, what string, layers int) {
	t.Helper()
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, tt.Animating(), tt.FrameRequested())
	}
	frames := tt.Stats().Frames
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn at rest", what, got)
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("%s: %d layers were made, and none may be: the phone draws no transition", what, got)
	}
}

// The rows come in one after the other as the data arrives: each StaggerRise dp below its place, the first setting off at once and the
// next one StaggerStep after it, settling on the default spatial spring, past its place by the overshoot of that spring at the most;
// and the window makes no layer.
func TestTheRowsOfTheProjectsTabRiseOneAfterAnother(t *testing.T) {
	_, still, _ := projectsMotion(t, true)
	untilShown(t, still, "web")
	still.Advance(2 * time.Second)
	place := map[string]float32{"app": below(t, still, "app"), "web": below(t, still, "web")}

	_, tt, _ := projectsMotion(t, false)
	layers := tt.Stats().Layers
	untilShown(t, tt, "web")
	path := map[string][]float32{}
	for range 60 {
		for name := range place {
			path[name] = append(path[name], below(t, tt, name))
		}
		tt.Frame()
	}
	set := map[string]int{}
	for name, want := range place {
		// The first row sets off in the frame that makes it, which the wait for the data may have drawn already.
		if got := path[name][0]; got-want > kit.StaggerRise+0.05 || got-want < kit.StaggerRise-1 {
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
	if gap := set["web"] - set["app"]; gap < 1 || gap > 3 {
		t.Errorf("the second row set off %d frames after the first, and rows set off %v apart (16 ms a frame)", gap, kit.StaggerStep)
	}
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	hold(t, tt, "the rows came in", layers)
}

// Where the phone asks for less motion the rows are in their places in the first frame, the tiles have no clock and do not shake, and
// the window asks for nothing.
func TestTheRowsOfTheProjectsTabAreInPlaceWhereThePhoneAsksForLessMotion(t *testing.T) {
	_, tt, _ := projectsMotion(t, true)
	layers := tt.Stats().Layers
	untilShown(t, tt, "web")
	first := map[string]float32{"app": below(t, tt, "app"), "web": below(t, tt, "web")}
	rest := shifted(t, tt, "app")
	for range 120 {
		tt.Frame()
		for name, want := range first {
			if got := below(t, tt, name); math.Abs(float64(got-want)) > 0.01 {
				t.Fatalf("%s moves: %.2f, from %.2f", name, got, want)
			}
		}
		if got := shifted(t, tt, "app"); math.Abs(float64(got-rest)) > 0.01 {
			t.Fatalf("the tile of app shakes where nothing moves: %.2f, from %.2f", got, rest)
		}
	}
	hold(t, tt, "nothing moves", layers)
}

// The tile of a project that misses tools shakes once, after its row has settled: it is pulled to one side, to the other and back, a
// little less each time, no further than ShakeReach, and then it rests. The tile of a project that misses none does not.
func TestTheTileOfAProjectThatMissesToolsShakesOnce(t *testing.T) {
	_, tt, _ := projectsMotion(t, false)
	untilShown(t, tt, "web")
	rest := map[string]float32{"app": shifted(t, tt, "app"), "web": shifted(t, tt, "web")}
	first, last, flips := -1, -1, 0
	var farthest, sign float32
	var calm float32
	for f := range 200 {
		tt.Frame()
		x := shifted(t, tt, "app") - rest["app"]
		if math.Abs(float64(x)) > 0.02 {
			if first < 0 {
				first = f
			}
			last = f
			farthest = max(farthest, float32(math.Abs(float64(x))))
			if sign != 0 && (x > 0) != (sign > 0) {
				flips++
			}
			sign = x
		}
		calm = max(calm, float32(math.Abs(float64(shifted(t, tt, "web")-rest["web"]))))
		if f == 199 && math.Abs(float64(x)) > 0.01 {
			t.Errorf("the tile is %.3f dp from its place once the shake is over", x)
		}
	}
	if first < 0 {
		t.Fatal("the tile of the project that misses tools did not shake")
	}
	if farthest < 0.4*pages.ShakeReach || farthest > 1.3*pages.ShakeReach {
		t.Errorf("the tile was pulled %.2f dp: the shake pulls it %d dp at the most", farthest, pages.ShakeReach)
	}
	if flips < 2 {
		t.Errorf("the tile crossed its place %d times in the shake: to one side, to the other and back", flips)
	}
	if began, settled := time.Duration(first)*16*time.Millisecond, kit.Expressive.DefaultSpatial.SettleTime(); began+2*16*time.Millisecond < settled {
		t.Errorf("the tile shook after %v, before its row had settled, which takes %v", began, settled)
	}
	if lasted := time.Duration(last-first) * 16 * time.Millisecond; lasted > 1500*time.Millisecond {
		t.Errorf("the shake lasted %v", lasted)
	}
	if calm > 0.01 {
		t.Errorf("the tile of a project that misses nothing shook by %.3f dp", calm)
	}
}

// The tile of a row is awake while a finger is on the row, and for the tail of a finger after it, 3 s, which is longer than the
// desktop's, 2 s, and then the window asks for nothing: it rests after the grace of the touch and the tail, not before.
func TestTheTileOfAProjectOnTheProjectsTabIsAwakeForTheTailOfAFingerAndNoLonger(t *testing.T) {
	_, tt, _ := projectsMotion(t, false)
	layers := tt.Stats().Layers
	untilShown(t, tt, "web")
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	hold(t, tt, "the entrance is over", layers)
	if err := tt.Hover("web"); err != nil {
		t.Fatal(err)
	}
	var rested time.Duration
	for f := 1; f <= int(10*time.Second/(16*time.Millisecond)); f++ {
		tt.Frame()
		if !tt.FrameRequested() && !tt.Animating() {
			rested = time.Duration(f) * 16 * time.Millisecond
			break
		}
	}
	// The springs of the row that it leans on settle within a second; the clock is awake for the grace and the tail.
	over := kit.AwakeGrace + kit.PhoneTail
	if rested < over-500*time.Millisecond || rested > over+time.Second {
		t.Errorf("the window asked for frames for %v after the finger came onto the row: the grace and the tail of a finger are %v", rested, over)
	}
	if desktop := kit.AwakeGrace + kit.DesktopTail; rested <= desktop+300*time.Millisecond {
		t.Errorf("the window rested after %v, with the tail of a desktop, %v, and not of a finger", rested, desktop)
	}
	hold(t, tt, "the tail is over", layers)
}

// A folder that is suggested is added with its own button, and the project that it makes drops from that button into the list above,
// growing as it goes, past its place by the overshoot of the spring at the most; the window makes no layer.
func TestAProjectThatIsAddedFromASuggestionDropsFromItsButton(t *testing.T) {
	_, tt, fake := projectsMotion(t, false)
	untilShown(t, tt, "/workspaces/docs")
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	add, ok := tt.Find("Add")
	if !ok {
		t.Fatalf("no button that adds the suggested folder: %q", tt.Texts())
	}
	layers := tt.Stats().Layers
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	// The folder is a project once the computer has said so, and its row is made as the list is read again.
	var path []ui.Rect
	deadline := time.Now().Add(5 * time.Second)
	for len(path) < 81 {
		if time.Now().After(deadline) {
			t.Fatalf("the project was shown in %d frames; the frame shows %q (requests %d)", len(path), tt.Texts(), len(fake.Requests("POST", "/api/projects")))
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
		// The row of the project has the mark of a development container, which that of the suggestion has not: the project of web has
		// one already.
		tags := 0
		for _, text := range tt.Texts() {
			if text == "Dev container" {
				tags++
			}
		}
		if tags > 1 || len(path) > 0 {
			if box, ok := tt.Find("docs"); ok {
				path = append(path, box)
			}
		}
	}
	// The first of them lays the row out and draws nothing of it.
	path = path[1:]
	end := path[len(path)-1]
	if way := end.Y - path[0].Y; way > -40 {
		t.Fatalf("the project went %.1f dp, from the button at %.0f to its place at %.0f, and the list is above the button", way, add.Y, end.Y)
	}
	if from := math.Abs(float64(path[0].Y - add.Center().Y)); from > 0.45*math.Abs(float64(end.Y-add.Center().Y)) {
		t.Errorf("the project is first seen at %.0f, away from the button that added it at %.0f, and its place is at %.0f", path[0].Y, add.Center().Y, end.Y)
	}
	for f, box := range path {
		if float64(end.Y-box.Y) > 0.04*math.Abs(float64(add.Center().Y-end.Y)) {
			t.Errorf("frame %d: the project is at %.1f, %.1f dp past its place at %.1f", f, box.Y, end.Y-box.Y, end.Y)
		}
	}
	if path[0].W > 0.9*end.W {
		t.Errorf("the title of the project is %.1f dp wide as it leaves the button and %.1f at its place: it grows as it goes", path[0].W, end.W)
	}
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	hold(t, tt, "the project dropped in", layers)
}

// A project that is removed collapses out on the default spatial spring, the rows after it gliding up to their places; the project that
// an undo puts back has no button to leave, and rises into its place from DropRise dp below it. The rows make no layer.
func TestAProjectThatIsRemovedCollapsesOutAndOneThatComesBackRises(t *testing.T) {
	root, tt, _ := projectsMotion(t, false)
	untilShown(t, tt, "web")
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	layers := tt.Stats().Layers
	followed := func() float32 { return below(t, tt, "broken") }
	before := followed()
	root.removeProject("/workspaces/web")
	var path []float32
	deadline := time.Now().Add(5 * time.Second)
	for len(path) == 0 || math.Abs(float64(path[0]-before)) < 0.01 {
		if time.Now().After(deadline) {
			t.Fatalf("the row after the one that was removed did not move; the frame shows %q", tt.Texts())
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
		path = append(path[:0], followed())
	}
	for range 59 {
		tt.Frame()
		path = append(path, followed())
	}
	tt.Advance(2 * time.Second)
	after := followed()
	if before-after < 40 {
		t.Fatalf("the row after the one that was removed is %.1f dp below the button, from %.1f: it did not glide up", after, before)
	}
	between := 0
	for f, y := range path {
		if y > before+0.5 || y < after-0.04*(before-after)-1 {
			t.Errorf("frame %d: the row after is at %.1f, outside its way from %.1f to %.1f", f, y, before, after)
		}
		if y < before-1 && y > after+1 {
			between++
		}
		if f > 0 && y > path[f-1]+1 && path[f-1] > after+1 {
			t.Errorf("frame %d: the row after went back down on its way, from %.1f to %.1f", f, path[f-1], y)
		}
	}
	if between < 3 {
		t.Errorf("the row after was seen on its way in %d frames only", between)
	}
	sdkWaitText(t, tt, "Undo")
	tt.Advance(time.Second)
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	var rise []float32
	deadline = time.Now().Add(5 * time.Second)
	for len(rise) < 40 {
		if time.Now().After(deadline) {
			t.Fatalf("the project did not come back; the frame shows %q", tt.Texts())
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
		if _, ok := tt.Find("web"); ok && (len(rise) > 0 || sdkHasText(tt, "Dev container")) {
			rise = append(rise, below(t, tt, "web"))
		}
	}
	rise = rise[1:]
	tt.Advance(2 * time.Second)
	place := below(t, tt, "web")
	for f, y := range rise {
		// The room that it grows into, which is nothing as it begins, leaves its content low besides (11 dp, measured).
		if y-place > pages.DropRise+12 || y-place < -1 {
			t.Errorf("frame %d: the project that came back is %.1f dp below its place: it rises from %d dp below it", f, y-place, pages.DropRise)
		}
	}
	if rise[0]-place < 0.4*pages.DropRise {
		t.Errorf("the project that came back is first seen %.1f dp below its place: it rises from %d dp below it", rise[0]-place, pages.DropRise)
	}
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	hold(t, tt, "the project is back", layers)
}

// The tag of the group comes into the row of a project as the project joins the group, and goes out of the row as it leaves, while the
// row stays where it is: the computer says the group, the phone reads it again, and the tag follows (as the desktop does).
func TestTheGroupTagOfARowComesAndGoesAsTheProjectJoinsAndLeaves(t *testing.T) {
	root, tt, fake := projectsMotion(t, false)
	untilShown(t, tt, "web")
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	place := below(t, tt, "app")
	setGroup := func(group string) {
		fake.mu.Lock()
		fake.Projects.Projects[0].Group = group
		fake.mu.Unlock()
		root.service.RefreshProjects()
	}
	waitFrames := func(what string, done func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !done() {
			if time.Now().After(deadline) {
				t.Fatalf("%s; the frame shows %q", what, tt.Texts())
			}
			tt.Frame()
			time.Sleep(2 * time.Millisecond)
		}
	}
	setGroup("Frontend")
	waitFrames("the tag of the group does not come into the row of app", func() bool { return sdkHasText(tt, "Frontend") })
	tt.Advance(2 * time.Second)
	if got := below(t, tt, "app"); got != place {
		t.Errorf("the row of app moved from %.1f to %.1f dp below the button as the tag came", place, got)
	}
	setGroup("")
	waitFrames("the tag of the group does not go out of the row of app", func() bool { return !sdkHasText(tt, "Frontend") })
	tt.Advance(2 * time.Second)
	if got := below(t, tt, "app"); got != place {
		t.Errorf("the row of app moved from %.1f to %.1f dp below the button as the tag went", place, got)
	}
}
