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

// The pages of the plugins are awake as they are touched (docs/en/dev/design-system.md#awake-on-touch): the rows of the list of the
// plugins, of the versions and of the registry settle in one after another as a page is shown, the versions come from the end (or from
// the start, as the tab that they are on is before or after the one that was shown), the mark of the version in use is stamped on, and
// the button that uses a version is filled across as it is pressed. None of it asks for a frame once it has settled. The tests of the
// other pages let the springs jump; these let them move, and step the clock 16 ms at a time.

import (
	"math"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// moving is the application with its springs moving, as it is where the desktop asks for no less motion, in a window `width` dp wide: one
// that is narrower than a page of a list and its details (twoPaneWidth) shows the details alone.
func moving(t *testing.T, width int) *testApp {
	t.Helper()
	ta := newTestApp(t, testsupport.FixtureRunner(), width, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	return ta
}

// pressed presses the widget as a person does, without letting the interface settle: what moves is seen as it moves.
func pressed(t *testing.T, ta *testApp, role kit.Role, name string) {
	t.Helper()
	if !ta.press(func(nodes []*kit.Node) (*kit.Node, bool) { return ta.findIn(nodes, role, name) }) {
		t.Fatalf("nothing to press: %s %q (%q)", role, name, ta.texts())
	}
}

// shownWithin draws frames until every one of the texts is shown, which is the first frame of the page that has them.
func shownWithin(t *testing.T, ta *testApp, texts ...string) {
	t.Helper()
	for range 12 {
		all := true
		for _, text := range texts {
			if _, ok := ta.tester.Find(text); !ok {
				all = false
			}
		}
		if all {
			return
		}
		ta.tester.Frame()
	}
	t.Fatalf("the frame does not show %q; it shows %q", texts, ta.texts())
}

// arrivalPaths steps the clock 16 ms at a time for `frames` frames, and says where each of the rows was in each of them, as `place` reads
// it of the box that the row is drawn in, from that of the part of the page that does not come in on its turn (ref): the page that the
// rows are on moves on its own, and the rows move on it. The rows are the texts or the names that show them. The registry of the widgets
// has where they were laid out and not where the pose that they come in with has them, so the boxes are those of the frame. rest is where
// they are once the springs have settled.
func arrivalPaths(t *testing.T, ta *testApp, rows []string, ref string, place func(mui.Rect) float32, frames int) (paths map[string][]float32, rest map[string]float32) {
	t.Helper()
	sample := func(into func(row string, at float32)) {
		anchor, ok := ta.tester.Find(ref)
		if !ok {
			t.Fatalf("the frame does not show %q", ref)
		}
		for _, row := range rows {
			box, ok := ta.tester.Find(row)
			if !ok {
				t.Fatalf("the frame does not show %q", row)
			}
			into(row, place(box)-place(anchor))
		}
	}
	paths = map[string][]float32{}
	for range frames {
		sample(func(row string, at float32) { paths[row] = append(paths[row], at) })
		ta.tester.Advance(16 * time.Millisecond)
	}
	ta.tester.Advance(2 * time.Second)
	rest = map[string]float32{}
	sample(func(row string, at float32) { rest[row] = at })
	return paths, rest
}

// checkStagger says that the rows came in one after another: each starts `from` dp from its place, comes nearer to it from one frame to
// the next until it is there (a spatial spring goes past its end by the little that its damping lets it, and comes back), is seen between
// its places, and the one before is nearer to its place than the one after in every frame, as it set off first.
func checkStagger(t *testing.T, rows []string, paths map[string][]float32, rest map[string]float32, from float32) {
	t.Helper()
	size := float32(math.Abs(float64(from)))
	for _, row := range rows {
		path := paths[row]
		if first := path[0] - rest[row]; math.Abs(float64(first-from)) > 0.6 {
			t.Errorf("%s starts %.1f dp from its place in the frame that shows it, want %.1f: %.1f", row, first, from, path)
		}
		between, nearest, arrived := 0, size, false
		for i, at := range path {
			off := float32(math.Abs(float64(at - rest[row])))
			if off > size+0.6 {
				t.Errorf("%s, frame %d: %.1f dp from its place, outside its way from %.1f", row, i, off, from)
			}
			if off > 0.5 && off < size-0.5 {
				between++
			}
			if arrived = arrived || off < 1.5; !arrived && off > nearest+0.05 {
				t.Errorf("%s, frame %d: went back to %.1f dp from its place, from %.1f", row, i, off, nearest)
			}
			if arrived && off > size*0.15 {
				t.Errorf("%s, frame %d: went %.1f dp past its place, more than the spring gives", row, i, off)
			}
			nearest = min(nearest, off)
		}
		if between < 3 {
			t.Errorf("%s was seen between its places in %d frames only: %.1f", row, between, path)
		}
		if last := path[len(path)-1]; math.Abs(float64(last-rest[row])) > 0.01 {
			t.Errorf("%s ends at %.2f after the frames, and at %.2f once settled", row, last, rest[row])
		}
	}
	// The first is further on than the second, and the second than the third, in every frame that they are on their way.
	for i := range paths[rows[0]] {
		var offs []float32
		for _, row := range rows {
			offs = append(offs, float32(math.Abs(float64(paths[row][i]-rest[row]))))
		}
		for j := 1; j < len(offs); j++ {
			if offs[j] < offs[j-1]-0.3 {
				t.Errorf("frame %d: %s is %.1f dp from its place and %s, which set off before it, %.1f", i, rows[j], offs[j], rows[j-1], offs[j-1]) //nolint:gosec // offs has a number for each of rows.
			}
		}
	}
}

// quiet says that the window asks for no frame once the rows are in their places, and that none were drawn after.
func quiet(t *testing.T, ta *testApp, what string) {
	t.Helper()
	ta.tester.Advance(time.Second)
	if ta.tester.Animating() || ta.tester.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, ta.tester.Animating(), ta.tester.FrameRequested())
	}
	frames := ta.tester.Stats().Frames
	ta.tester.Advance(time.Second)
	ta.tester.Advance(time.Second)
	if got := ta.tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn after the rows were in their places", what, got)
	}
}

func rowY(r mui.Rect) float32 { return r.Y }
func rowX(r mui.Rect) float32 { return r.X }

func TestThePluginsOfTheListSettleInOneAfterAnother(t *testing.T) {
	ta := moving(t, windowWidth)
	pressed(t, ta, kit.RoleButton, "Toolchain")
	rows := []string{"maven, 3.9.16", "mvn2, No version in use", "nodejs, 24.11.1"}
	shownWithin(t, ta, append(rows, "Add plugin")...)
	layers := ta.tester.Stats().Layers
	paths, rest := arrivalPaths(t, ta, rows, "Add plugin", rowY, 30)
	// They rise from kit.StaggerRise dp below their places.
	checkStagger(t, rows, paths, rest, kit.StaggerRise)
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the rows came in: they move by their pose, which draws none", made)
	}
	quiet(t, ta, "the list of the plugins")
}

func TestTheVersionsOfAPluginComeInFromTheEnd(t *testing.T) {
	ta := moving(t, 800)
	ta.button("Toolchain")
	ta.tester.Advance(2 * time.Second)
	pressed(t, ta, kit.RoleListItem, "nodejs, 24.11.1")
	rows := []string{"24.11.1", "22.21.0"}
	shownWithin(t, ta, append(rows, "Add version")...)
	layers := ta.tester.Stats().Layers
	paths, rest := arrivalPaths(t, ta, rows, "Add version", rowX, 30)
	// They come from the end, which is the side that the page of a plugin comes from.
	checkStagger(t, rows, paths, rest, 24)
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the versions came in: they move by their pose, which draws none", made)
	}
	quiet(t, ta, "the versions of the plugin")
}

func TestThePagesOfThePluginsAreInTheirPlacesAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	ta := newTestApp(t, testsupport.FixtureRunner(), 800, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Toolchain")
	rows := []string{"maven, 3.9.16", "mvn2, No version in use", "nodejs, 24.11.1"}
	at := func(texts ...string) map[string]mui.Rect {
		found := map[string]mui.Rect{}
		for _, text := range texts {
			box, ok := ta.tester.Find(text)
			if !ok {
				t.Fatalf("the frame does not show %q; it shows %q", text, ta.texts())
			}
			found[text] = box
		}
		return found
	}
	before := at(rows...)
	ta.tester.Advance(2 * time.Second)
	for text, box := range at(rows...) {
		if before[text] != box {
			t.Errorf("%s is at %+v in the frame that shows it, and at %+v at rest: it moved where nothing moves", text, before[text], box)
		}
	}
	ta.item("nodejs")
	versions := at("24.11.1", "22.21.0")
	ta.tester.Advance(2 * time.Second)
	for text, box := range at("24.11.1", "22.21.0") {
		if versions[text] != box {
			t.Errorf("%s is at %+v in the frame that shows it, and at %+v at rest: it moved where nothing moves", text, versions[text], box)
		}
	}
	quiet(t, ta, "the pages of the plugins, where nothing moves")
}

func TestTheRowsOfATabComeInFromTheSideThatTheTabIsOn(t *testing.T) {
	ta := moving(t, 800)
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	// The options are after the versions: their rows come from the end.
	pressed(t, ta, kit.RoleButton, "Options")
	shownWithin(t, ta, "Plugin 0.5.6", "Add version")
	layers := ta.tester.Stats().Layers
	paths, rest := arrivalPaths(t, ta, []string{"Plugin 0.5.6"}, "Add version", rowX, 30)
	checkStagger(t, []string{"Plugin 0.5.6"}, paths, rest, 24)
	// And the versions are before them: they come from the start.
	pressed(t, ta, kit.RoleButton, "Versions (2)")
	shownWithin(t, ta, "24.11.1", "22.21.0", "Add version")
	paths, rest = arrivalPaths(t, ta, []string{"24.11.1", "22.21.0"}, "Add version", rowX, 30)
	checkStagger(t, []string{"24.11.1", "22.21.0"}, paths, rest, -24)
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the rows of the tabs came in: they move by their pose, which draws none", made)
	}
	quiet(t, ta, "the tabs of the plugin")
}

// pixel is the colour of the window at the point, in dp.
func pixel(ta *testApp, x, y float32) [3]uint8 {
	c := ta.tester.Image().RGBAAt(int(x), int(y))
	return [3]uint8{c.R, c.G, c.B}
}

func TestTheButtonThatUsesAVersionIsFilledAcrossAsItIsPressed(t *testing.T) {
	ta := moving(t, windowWidth)
	// The use of the version takes a moment, as it does: the row shows the work after the fill has crossed the button.
	process := testsupport.NewFakeRunningProcess()
	ta.runner.OnStart("use --global nodejs@22.21.0", func() *testsupport.FakeRunningProcess { return process })
	ta.t.Cleanup(func() { process.Exit(0) })
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	before, ok := ta.find(kit.RoleButton, "Use")
	if !ok {
		t.Fatalf("no button Use; the frame shows %q", ta.texts())
	}
	// The colour that the button has, which it is filled over.
	was := pixel(ta, before.Rect.X+2, before.Rect.Y+before.Rect.H/2)
	layers := ta.tester.Stats().Layers
	pressed(t, ta, kit.RoleButton, "Use")
	// Where the button is now, which pressing it may have scrolled the page to.
	use, ok := ta.find(kit.RoleButton, "Use")
	if !ok {
		t.Fatalf("no button Use; the frame shows %q", ta.texts())
	}
	more, ok := ta.find(kit.RoleButton, "More ways to use this version")
	if !ok {
		t.Fatalf("no button of the other ways to use it; the frame shows %q", ta.texts())
	}
	left, right, mid := use.Rect.X+2, more.Rect.X+more.Rect.W-2, use.Rect.Y+use.Rect.H/2
	// front is how many of the points along the button, from its start, are of the colour of the fill, which is the colour that the start
	// of the button has once it is filled: the colour that it had is the one of the button itself.
	front := func() (columns, of int) {
		fill := pixel(ta, left, mid)
		for x := left; x <= right; x += 6 {
			of++
			if fill != was && pixel(ta, x, mid) == fill {
				columns++
			}
		}
		return columns, of
	}
	var fronts []int
	var full, swapped int
	of := 0
	for i := range 40 {
		var columns int
		columns, of = front()
		fronts = append(fronts, columns)
		// The button is there, to be filled, until the row shows the work in its place.
		if _, using := ta.tester.Find("Use"); !using && swapped == 0 {
			swapped = i + 1
		}
		if full == 0 && columns == of {
			full = i + 1
		}
		ta.tester.Advance(16 * time.Millisecond)
		ta.runMain()
	}
	// The fill crosses from the start of the button to its end, a part of it more in each frame, and covers it.
	between := 0
	for i, columns := range fronts {
		if columns > 0 && columns < of {
			between++
		}
		if i > 0 && columns < fronts[i-1] && fronts[i-1] < of {
			t.Errorf("frame %d: the fill went back to %d of %d points, from %d", i, columns, of, fronts[i-1])
		}
	}
	if between < 2 || full == 0 {
		t.Errorf("the fill was seen between its ends in %d frames, and covered the button at frame %d: %v of %d", between, full, fronts, of)
	}
	// The row shows the work once the fill has crossed, and not before: the button is there while it does.
	if swapped == 0 {
		t.Errorf("the row never showed the work: %v", fronts)
	} else if swapped <= full {
		t.Errorf("the row showed the work in frame %d, as the fill covered the button in frame %d: the fill is the last that the button shows", swapped, full)
	}
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the button was filled: the fill is a clip, which draws none", made)
	}
	process.Exit(0)
	ta.until("the use task to end", func() bool { return ta.app.model().Tasks.ActiveCount() == 0 })
	ta.settle()
	// The snack bar that says that the work is done stays for a few seconds, which it asks for frames for.
	ta.tester.Advance(8 * time.Second)
	quiet(t, ta, "the button that uses a version")
}

func TestTheMarkOfTheVersionInUseIsStampedOnWhereAnotherVersionBecomesIt(t *testing.T) {
	ta := moving(t, windowWidth)
	process := testsupport.NewFakeRunningProcess()
	ta.runner.OnStart("use --global nodejs@22.21.0", func() *testsupport.FakeRunningProcess { return process })
	ta.t.Cleanup(func() { process.Exit(0) })
	var used atomic.Bool
	ta.runner.OnDynamic("current", func() core.ProcessOutput {
		out := testsupport.FixtureOutput("current", 0)
		if used.Load() {
			out.Stdout = strings.ReplaceAll(out.Stdout, "24.11.1", "22.21.0")
		}
		return out
	})
	ta.button("Toolchain")
	ta.tester.Advance(2 * time.Second)
	// The mark that the version in use comes with is in its place from the start: the page arrives as a whole, and not mark by mark.
	pressed(t, ta, kit.RoleListItem, "nodejs, 24.11.1")
	shownWithin(t, ta, "Global")
	if box, _ := ta.tester.Find("Global"); math.Abs(float64(box.W-markSize)) > 0.5 {
		t.Errorf("the mark that the page is made with is %.1f dp wide in the frame that shows it, want %.1f", box.W, float32(markSize))
	}
	ta.tester.Advance(2 * time.Second)
	pressed(t, ta, kit.RoleButton, "Use")
	ta.tester.Advance(time.Second)
	used.Store(true)
	process.Exit(0)
	// The width of the mark as it is drawn, in each frame from the one that shows it.
	var sizes []float32
	layers := 0
	for range 400 {
		ta.runMain()
		ta.tester.Advance(16 * time.Millisecond)
		if box, ok := ta.tester.Find("Global"); ok && box.W != markSize {
			if len(sizes) == 0 {
				layers = ta.tester.Stats().Layers
			}
			sizes = append(sizes, box.W)
		} else if len(sizes) > 0 {
			sizes = append(sizes, box.W)
		}
		if len(sizes) >= 30 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(sizes) < 30 {
		t.Fatalf("the mark did not come to the version that is in use: %.1f", sizes)
	}
	// It starts at half of its size, grows through the sizes between, goes a little past its own on the spring, and settles on it.
	if sizes[0] > markSize*0.7 {
		t.Errorf("the mark starts %.1f dp wide, want about %.1f: %.1f", sizes[0], float32(markSize)*0.5, sizes)
	}
	most, between := float32(0), 0
	for _, size := range sizes {
		most = max(most, size)
		if size > markSize*0.6 && size < markSize-0.5 {
			between++
		}
	}
	if between < 2 {
		t.Errorf("the mark was seen between its sizes in %d frames only: %.1f", between, sizes)
	}
	if most <= markSize+0.3 || most > markSize*1.25 {
		t.Errorf("the mark goes to %.1f dp, which is not the little past %d that a stamp gives: %.1f", most, markSize, sizes)
	}
	if last := sizes[len(sizes)-1]; math.Abs(float64(last-markSize)) > 0.05 {
		t.Errorf("the mark settles at %.2f dp, want %d", last, markSize)
	}
	// It fades in a layer as large as the mark, and no larger: a few at the most, and none once it is in its place.
	ta.tester.Advance(8 * time.Second)
	if made := ta.tester.Stats().Layers - layers; made > 8 {
		t.Errorf("%d layers were made as the mark was stamped on", made)
	}
	quiet(t, ta, "the mark of the version in use")
}

// markSize is the size of the mark of the version in use, in dp.
const markSize = 24

// firstVersions are the names of the first rows of the versions to download, in the order that they are drawn, once the page shows them.
func firstVersions(ta *testApp, count int) []string {
	var names []string
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleListItem && n.Name != "" && n.Name[0] >= '0' && n.Name[0] <= '9' && !strings.Contains(n.Name, ",") && len(names) < count {
			names = append(names, n.Name)
		}
	}
	return names
}

func TestTheVersionsToDownloadRiseAsTheyAreListed(t *testing.T) {
	ta := moving(t, 800)
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	pressed(t, ta, kit.RoleButton, "Add version")
	// The list comes a moment after the button is pressed, as vfox lists the versions of the plugin.
	var rows []string
	for range 600 {
		ta.runMain()
		ta.tester.Frame()
		if rows = firstVersions(ta, 3); len(rows) == 3 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if len(rows) != 3 {
		t.Fatalf("the versions did not come: %q; the frame shows %q", rows, ta.texts())
	}
	layers := ta.tester.Stats().Layers
	// They rise from kit.StaggerRise dp below their places, as the rows of the list of the plugins do, and not from a side.
	paths, rest := arrivalPaths(t, ta, rows, "Versions", rowY, 30)
	checkStagger(t, rows, paths, rest, kit.StaggerRise)
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the versions came in: they move by their pose, which draws none", made)
	}
	quiet(t, ta, "the versions to download")
}

// buttonLevelWith is the button of the name whose middle is level with y, the row of a list that it is in: the buttons of the rows are
// named alike.
func buttonLevelWith(ta *testApp, name string, y float32) (*kit.Node, bool) {
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleButton && n.Name == name && math.Abs(float64(n.Rect.Y+n.Rect.H/2-y)) < 30 {
			return n, true
		}
	}
	return nil, false
}

func TestTheRowOfAVersionBecomesTheProgressAndThenTheCheck(t *testing.T) {
	ta := moving(t, 800)
	process := testsupport.NewFakeRunningProcess()
	ta.runner.OnStart("install --yes nodejs@26.15.0", func() *testsupport.FakeRunningProcess { return process })
	ta.t.Cleanup(func() { process.Exit(0) })
	var installed atomic.Bool
	ta.runner.OnDynamic("list", func() core.ProcessOutput {
		out := testsupport.FixtureOutput("list", 0)
		if installed.Load() {
			out.Stdout = strings.ReplaceAll(out.Stdout, "  ├──24.11.1", "  ├──26.15.0\n  ├──24.11.1")
		}
		return out
	})
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	pressed(t, ta, kit.RoleButton, "Add version")
	var rows []string
	for range 600 {
		ta.runMain()
		ta.tester.Frame()
		if rows = firstVersions(ta, 1); len(rows) == 1 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if len(rows) != 1 {
		t.Fatalf("the versions did not come; the frame shows %q", ta.texts())
	}
	ta.tester.Advance(2 * time.Second)
	text, ok := ta.tester.Find("26.15.0")
	if !ok {
		t.Fatalf("no row of 26.15.0; the frame shows %q", ta.texts())
	}
	level := text.Y + text.H/2
	install, ok := buttonLevelWith(ta, "Install nodejs 26.15.0", level)
	if !ok {
		t.Fatalf("no button to install 26.15.0; the frame shows %q", ta.texts())
	}
	ta.pressNode(install)
	// The progress comes in from the end, in place of the buttons, as the rows do.
	var cancels []float32
	for range 24 {
		ta.runMain()
		ta.tester.Advance(16 * time.Millisecond)
		if n, ok := buttonLevelWith(ta, "Cancel", level); ok {
			cancels = append(cancels, n.El.Bounds().X)
		}
	}
	if len(cancels) < 20 {
		t.Fatalf("the progress was seen in %d frames only: %v", len(cancels), ta.texts())
	}
	rest := cancels[len(cancels)-1]
	if first := cancels[0] - rest; first < 8 || first > pages.SideFrom+0.6 {
		t.Errorf("the progress starts %.1f dp from its place, want up to %d: %.1f", first, pages.SideFrom, cancels)
	}
	for i := 1; i < len(cancels); i++ {
		if cancels[i] > cancels[i-1]+0.05 && cancels[i-1] > rest+1.5 {
			t.Errorf("frame %d: the progress went back to %.1f, from %.1f", i, cancels[i], cancels[i-1])
		}
	}
	// And the work ends in the check: the version is installed, and the row says so with the mark stamped on where the progress was.
	installed.Store(true)
	process.WriteStderr("\rDownloading...  100% [========]\r")
	process.Exit(0)
	var sizes []float32
	for range 400 {
		ta.runMain()
		ta.tester.Advance(16 * time.Millisecond)
		if n, ok := buttonLevelWith(ta, "Installed", level); ok {
			sizes = append(sizes, n.El.Bounds().W)
			if len(sizes) >= 24 {
				break
			}
		}
		time.Sleep(time.Millisecond)
	}
	if len(sizes) < 24 {
		t.Fatalf("the row did not come to the check: %.1f; the frame shows %q", sizes, ta.texts())
	}
	final := sizes[len(sizes)-1]
	if sizes[0] > final*0.8 {
		t.Errorf("the check starts %.1f dp wide, and ends %.1f: it is stamped on, from half of its size: %.1f", sizes[0], final, sizes)
	}
	most := float32(0)
	for _, size := range sizes {
		most = max(most, size)
	}
	if most <= final+0.3 || most > final*1.25 {
		t.Errorf("the check goes to %.1f dp, which is not the little past %.1f that a stamp gives: %.1f", most, final, sizes)
	}
	ta.tester.Advance(8 * time.Second)
	quiet(t, ta, "the row of the version installed")
}

// pressedOnAGPU presses the widget as pressed does, in a window that a GPU draws: the page that it brings reads whether the processor draws
// the window as it is made (kit.Env.Software), which the window says again in each frame that it paints, and the tester is drawn by the
// processor.
func pressedOnAGPU(t *testing.T, ta *testApp, role kit.Role, name string) { //nolint:unparam // As pressed does, it takes the role of what it presses; every one is a button so far.
	t.Helper()
	n, ok := ta.findIn(ta.nodes(), role, name)
	if !ok {
		t.Fatalf("nothing to press: %s %q (%q)", role, name, ta.texts())
	}
	ta.app.env.Software.Set(false)
	ta.tester.ClickAt(pressPoint(n))
}

func TestTheCardsOfTheRegistryRiseARowAfterAnother(t *testing.T) {
	ta := moving(t, windowWidth)
	ta.button("Toolchain")
	ta.tester.Advance(time.Second)
	// The registry is read already, as it is where it is opened a second time: the cards are made in the frame that the press brings the
	// page in, which is the one that the window is a GPU's in (the window says again in each frame that it paints that the processor draws
	// it, so the cards that come with the registry, some frames later, would be made in a window that the processor draws).
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: true})
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	ta.settle()
	ta.button("Toolchain")
	ta.tester.Advance(3 * time.Second)
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	pressedOnAGPU(t, ta, kit.RoleButton, "Add plugin")
	for range 400 {
		ta.runMain()
		ta.tester.Frame()
		if ta.app.model().Registry.HasValue() {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	// The first card of each of the first three rows.
	cards := []string{"chaosblade", "crystal", "dotnet"}
	shownWithin(t, ta, append(cards, "Plugins")...)
	layers := ta.tester.Stats().Layers
	paths, rest := arrivalPaths(t, ta, cards, "Plugins", rowY, 30)
	checkStagger(t, cards, paths, rest, kit.StaggerRise)
	if made := ta.tester.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the cards came in: they move by their pose, which draws none", made)
	}
	quiet(t, ta, "the registry")
}

// The menu of the button that adds a version opens from the button: it hangs from the end of the arrow of the split button, the box that
// the kit's menu grows from (kit.TestAMenuGrowsFromWhereItMeetsItsAnchor holds the growth to that box), and its entries come in one after
// another as those of every menu do.
func TestTheMenuOfTheButtonThatAddsAVersionHangsFromTheButton(t *testing.T) {
	ta := moving(t, windowWidth)
	ta.button("Toolchain")
	ta.item("nodejs")
	ta.tester.Advance(2 * time.Second)
	anchor, ok := ta.find(kit.RoleButton, "More ways to add")
	if !ok {
		t.Fatalf("no button of the other ways to add a version; the frame shows %q", ta.texts())
	}
	pressed(t, ta, kit.RoleButton, "More ways to add")
	for range 6 {
		ta.tester.Frame()
	}
	ta.tester.Advance(time.Second)
	var menu *kit.Node
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleMenu {
			menu = n
		}
	}
	if menu == nil {
		t.Fatalf("the menu did not open; the frame shows %q", ta.texts())
	}
	// It is below the arrow and ends where the arrow ends, as a menu at the end of a row does (MenuOptions.AlignEnd).
	if gap := menu.Rect.Y - (anchor.Rect.Y + anchor.Rect.H); gap < 0 || gap > 12 {
		t.Errorf("the menu is %.1f dp below its anchor, want within a few", gap)
	}
	if edge := menu.Rect.X + menu.Rect.W - (anchor.Rect.X + anchor.Rect.W); math.Abs(float64(edge)) > 1 {
		t.Errorf("the end of the menu is %.1f dp from the end of its anchor", edge)
	}
	for _, entry := range []string{"Download a version…", "Link one on this computer…", "Install by name…"} {
		if _, ok := ta.find(kit.RoleMenuItem, entry); !ok {
			t.Errorf("the menu has no entry %q; it shows %q", entry, ta.texts())
		}
	}
}

// The budgets of a frame of the pages of the plugins as their rows come in (docs/en/dev/design-system.md#awake-on-touch): the software
// renderer, which is the processor of the Tester, draws a window of 1280 by 800 dp in 8 ms at the median and 16 ms at the 95th percentile,
// which is what a frame of a display of 60 Hz has, and never in more than 2.5 times what a frame of the same page at rest costs. The two
// times are those of the machine that the budgets were set on, and stretch where the machine that draws is slower (frametime.Machine.Budget,
// up to three times): the ratio is the same on every machine.
const (
	pageMedian   = 8 * time.Millisecond
	pageP95      = 16 * time.Millisecond
	pageFrames   = 60
	pageAttempts = 5
	pageRatio    = 2.5
)

// pageBuilt is how many of the first frames after a touch make the page that it brings (the rows are made as the list is laid out, and the
// text of each is shaped): they cost the same where nothing moves, and are not what the budgets are for.
const pageBuilt = 3

// pageCosts are what the frames of a page cost where the clock steps 16 ms and the software renderer draws the window: at the median and at
// the 95th percentile, over the frames after those that make the page, and what a frame costs at rest.
type pageCosts struct{ median, p95, rest time.Duration }

// pageCost measures a page where its rows come in and where they do not (pages.SetArrival), with the springs of the rest of the page moving
// in both, as the page transition of the shell does: what the page cost before its rows moved. It is the best of the attempts, as a frame
// that waited for a core is not a frame of the page, and so is the machine that the budgets are for (frametime.Machine.Fastest): it is
// measured in each attempt, as the processor may have been busy at one moment and not at the next.
func pageCost(t *testing.T, ready func(t *testing.T) *testApp, touch func(ta *testApp)) (moves, before pageCosts, m frametime.Machine) {
	t.Helper()
	run := func(arrival bool) pageCosts {
		defer pages.SetArrival(arrival)()
		ta := ready(t)
		touch(ta)
		var times []time.Duration
		for i := range pageFrames {
			start := time.Now()
			ta.tester.Advance(16 * time.Millisecond)
			ta.tester.Image()
			if i >= pageBuilt {
				times = append(times, time.Since(start))
			}
		}
		ta.tester.Advance(10 * time.Second)
		var rests []time.Duration
		for range pageFrames {
			start := time.Now()
			ta.tester.Advance(0)
			ta.tester.Image()
			rests = append(rests, time.Since(start))
		}
		return pageCosts{frametime.Percentile(times, 0.5), frametime.Percentile(times, 0.95), frametime.Percentile(rests, 0.5)}
	}
	best := func(now, was pageCosts, first bool) pageCosts {
		if first || now.p95 < was.p95 {
			return now
		}
		return was
	}
	for attempt := range pageAttempts {
		if attempt == 0 {
			m = frameMachine(t)
		} else {
			m = m.Fastest(frameMachine(t))
		}
		moves, before = best(run(true), moves, attempt == 0), best(run(false), before, attempt == 0)
		if moves.median <= m.Budget(pageMedian)/2 && moves.p95 <= m.Budget(pageP95)/2 {
			break
		}
	}
	return moves, before, m
}

// pageCase is a touch that brings the rows of a page of the plugins in, and the window that it is made in.
type pageCase struct {
	name  string
	ready func(t *testing.T) *testApp
	touch func(ta *testApp)
	// fill says that it is the fill of a button, which pages.SetArrival does not switch off: there is no frame of the same page without
	// it to be measured against, and the test of its clip (pages.TestTheClipOfAFillAllocatesNothing) holds what it allocates of its own.
	fill bool
	// repaints says that the window is drawn as a graphics processor draws it, by the rasterizer of the tester: a graphics processor moves a
	// block that it has drawn, and the rasterizer paints it again in every frame in which it moves (the avatars in it hash their names, its
	// paths are drawn anew), which the frames without the rows do not. What the frames allocate with and without the rows are then not the same
	// work, and what the rows allocate of their own is held by the lines of the code of the motion, as it is for a fill.
	repaints bool
}

// pageCases are the touches that the budgets of the frames measure: the list of the plugins, the versions of one and its options, the
// versions of one with two hundred of them, the cards of the registry, the button that uses a version, and the page of the SDKs of the
// system and that of the notices.
func pageCases() []pageCase {
	windowOf := func(t *testing.T, runner *testsupport.FakeProcessRunner) *testApp {
		ta := newTestApp(t, runner, 1280, 800, settings.NewMemorySettingsStore(settings.DefaultSettings()))
		ta.start()
		ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
		return ta
	}
	window := func(t *testing.T) *testApp { return windowOf(t, testsupport.FixtureRunner()) }
	toolchain := func(t *testing.T) *testApp {
		ta := window(t)
		ta.button("Toolchain")
		ta.tester.Advance(3 * time.Second)
		return ta
	}
	return append([]pageCase{
		{"the list of the plugins comes in", window, func(ta *testApp) { pressed(ta.t, ta, kit.RoleButton, "Toolchain") }, false, false},
		{"the versions of a plugin come in", toolchain, func(ta *testApp) { pressed(ta.t, ta, kit.RoleListItem, "nodejs, 24.11.1") }, false, false},
		{"the tab of the options comes in", func(t *testing.T) *testApp {
			ta := toolchain(t)
			ta.item("nodejs")
			ta.tester.Advance(3 * time.Second)
			return ta
		}, func(ta *testApp) { pressed(ta.t, ta, kit.RoleButton, "Options") }, false, false},
		// A plugin that has been installed from for years has hundreds of versions, each a row of the list of the details, which makes only
		// those near what shows (versionsInTheTab): they come in under the tab of the options, which collapses.
		{"the tab of two hundred versions comes back", func(t *testing.T) *testApp {
			runner := testsupport.FixtureRunner()
			runner.On("list", core.ProcessOutput{Stdout: placeVersionsOf(200)})
			ta := windowOf(t, runner)
			ta.button("Toolchain")
			ta.tester.Advance(3 * time.Second)
			ta.item("nodejs")
			ta.tester.Advance(3 * time.Second)
			ta.button("Options")
			ta.tester.Advance(3 * time.Second)
			return ta
		}, func(ta *testApp) { pressed(ta.t, ta, kit.RoleButton, "Versions (200)") }, false, false},
		// The registry is read already, as it is where it is opened a second time: what is measured is the cards coming in, and not the
		// registry coming from vfox.
		{"the cards of the registry come in", func(t *testing.T) *testApp {
			ta := toolchain(t)
			ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: true})
			ta.openRegistry()
			ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
			ta.settle()
			ta.button("Toolchain")
			ta.tester.Advance(3 * time.Second)
			ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
			return ta
		}, func(ta *testApp) { pressed(ta.t, ta, kit.RoleButton, "Add plugin") }, false, false},
		{"the button that uses a version is filled", func(t *testing.T) *testApp {
			ta := toolchain(t)
			ta.item("nodejs")
			ta.tester.Advance(3 * time.Second)
			return ta
		}, func(ta *testApp) { pressed(ta.t, ta, kit.RoleButton, "Use") }, true, false},
	}, systemPageCases()...)
}

func TestTheFramesOfThePagesOfThePluginsAreWithinTheBudgets(t *testing.T) {
	frametime.Skip(t)
	for _, c := range pageCases() {
		t.Run(c.name, func(t *testing.T) {
			moves, still, m := pageCost(t, c.ready, c.touch)
			medianBudget, p95Budget := m.Budget(pageMedian), m.Budget(pageP95)
			ms := func(d time.Duration) float64 { return float64(d) / 1e6 }
			t.Logf("a frame costs %.2f ms at the median and %.2f ms at the 95th percentile as its rows come in, %.2f and %.2f where they do not, and %.2f ms at rest (%v, so that the budgets are %v and %v)",
				ms(moves.median), ms(moves.p95), ms(still.median), ms(still.p95), ms(moves.rest), m, medianBudget, p95Budget)
			if moves.median > medianBudget {
				t.Errorf("a frame costs %v at the median (budget %v)", moves.median, medianBudget)
			}
			// The frames that are slower than the budget at the 95th percentile are those that the page transition of the shell makes, which
			// moves the whole page: the rows do not add to them.
			if moves.p95 > p95Budget && float64(moves.p95) > pageRatio*float64(still.p95) {
				t.Errorf("a frame costs %v at the 95th percentile (budget %v), more than %.1f times the %v that it costs where the rows do not come in", moves.p95, p95Budget, pageRatio, still.p95)
			}
			// A median under a millisecond is too small for a ratio of it to say anything, on the machine of the budgets, and a slower
			// machine has the more of it that it is slower by.
			if moves.median > m.Budget(time.Millisecond) && float64(moves.median) > pageRatio*float64(still.median) {
				t.Errorf("a frame costs %v at the median as the rows come in, more than %.1f times the %v that it costs where they do not", moves.median, pageRatio, still.median)
			}
		})
	}
}

// allocationsPerFrame is testing.AllocsPerRun without the costliest of its runs: as a page changes, the toolkit shapes texts anew in one
// frame, more of them in one window than in another, which says nothing of what the rows allocate in every frame.
func allocationsPerFrame(runs uint64, step func()) float64 {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	step()
	var before, after runtime.MemStats
	var total, most uint64
	for range runs {
		runtime.ReadMemStats(&before)
		step()
		runtime.ReadMemStats(&after)
		n := after.Mallocs - before.Mallocs
		total, most = total+n, max(most, n)
	}
	return float64((total - most) / (runs - 1))
}

// The files of the code of the motion of the pages of the plugins and of the plan, which the budgets of the allocations of a frame hold to
// none (docs/en/dev/design-system.md#the-plugins-in-motion).
var motionFiles = []string{"/ui/pages/toolchain_motion.go", "/ui/pages/dialog_steps.go"}

// The code of the motion of the pages of the plugins allocates nothing of its own in a frame: the poses and the clips that the rows were made
// with go on their way on the springs that they set off, so that no line of the code of the motion allocates in the frames in which the
// rows move, and a frame in which they move allocates what the toolkit allocates to draw the page where they do not come in, and not more
// (which is where the toolkit paints what moves, as the page transition of the shell does in both). A window at rest allocates nothing.
func TestTheMotionOfThePagesOfThePluginsAllocatesNothingOfItsOwnInAFrame(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	// Text on the pixel grid, where a desktop of Linux has it by default between pixels: there a glyph is rasterized for each of
	// four positions within a pixel the first time that it is drawn at it, so that rows that slide in fill the glyph cache of their
	// window as they go, which the rows that are in place do not. What is measured is what a frame of the motion allocates, not
	// what the cache holds yet; on the grid a glyph has one position wherever its row is.
	hintedText(t)
	for _, c := range pageCases() {
		t.Run(c.name, func(t *testing.T) {
			// frames is what a frame allocates while the rows are on their way and what one allocates at rest.
			frames := func(arrival bool) (moving, rest float64) {
				defer pages.SetArrival(arrival)()
				ta := c.ready(t)
				c.touch(ta)
				for range pageBuilt {
					ta.tester.Advance(16 * time.Millisecond)
				}
				drawn := ta.tester.Stats().Frames
				moving = allocationsPerFrame(10, func() { ta.tester.Advance(16 * time.Millisecond) })
				if got := ta.tester.Stats().Frames - drawn; got < 11 {
					t.Fatalf("the page is not on its way: %d frames were drawn in 11 steps", got)
				}
				ta.tester.Advance(10 * time.Second)
				rest = testing.AllocsPerRun(40, func() { ta.tester.Advance(0) })
				return moving, rest
			}
			// The window is not the only thing that allocates in the process: the services of the tests that ran before go on in the background,
			// and what they allocate in the meantime is counted too. One window in a dozen also reads a few more or less than the others, so the
			// median of three is taken of the frames on the way: the least of them, taken of the page whose rows are in place, would hold the
			// rows to a window that drew less. A window at rest allocates nothing, so the least of three is its own.
			best := func(arrival bool) (moving, rest float64) {
				var ways [3]float64
				rest = math.Inf(1)
				for i := range ways {
					m, r := frames(arrival)
					ways[i], rest = m, min(rest, r)
				}
				slices.Sort(ways[:])
				return ways[1], rest
			}
			with, atRest := best(true)
			without, _ := best(false)
			t.Logf("allocations per frame: %.0f as the rows come in, %.0f where they do not, %.0f at rest", with, without, atRest)
			if atRest != 0 {
				t.Errorf("a frame of the window at rest allocates %.0f times", atRest)
			}
			// The frames of a page on its way allocate nearly the same but for one in which the toolkit shapes texts anew, which is left out
			// (allocationsPerFrame): a difference is the rows'. The fill of a button is not switched off by pages.SetArrival, so it has no
			// frame without it to be measured against: the lines below hold it.
			if !c.fill && !c.repaints && with > without+1 {
				t.Errorf("a frame as the rows come in allocates %.0f times, and %.0f where they do not: the rows allocate %.0f times of their own", with, without, with-without)
			}
			// Where the allocations are made: the lines of the code of the motion are none of them.
			ta := c.ready(t)
			c.touch(ta)
			for range pageBuilt {
				ta.tester.Advance(16 * time.Millisecond)
			}
			before := ta.tester.Stats().Frames
			sites := testsupport.Allocations(func() {
				for range 6 {
					ta.tester.Advance(16 * time.Millisecond)
				}
			})
			if drawn := ta.tester.Stats().Frames - before; drawn < 6 || sites.Total() == 0 {
				t.Fatalf("the frames of the page were not recorded: %d drawn, %d allocations", drawn, sites.Total())
			}
			if own := sites.In(motionFiles...); len(own) > 0 {
				t.Errorf("the code of the motion allocated in the frames in which the rows moved: %v", own)
			}
		})
	}
}

func TestTheCardsOfTheRegistryAreInTheirPlacesAtOnceWhereTheProcessorDrawsTheWindow(t *testing.T) {
	ta := moving(t, windowWidth)
	ta.button("Toolchain")
	ta.tester.Advance(time.Second)
	if !ta.app.env.Software.Peek() {
		t.Fatal("the tester is drawn by the processor, and the environment follows it")
	}
	pressed(t, ta, kit.RoleButton, "Add plugin")
	for range 400 {
		ta.runMain()
		ta.tester.Frame()
		if ta.app.model().Registry.HasValue() {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	cards := []string{"chaosblade", "crystal", "dotnet"}
	shownWithin(t, ta, append(cards, "Plugins")...)
	// The page comes in as a whole, on the transition of the shell, and the cards are where they are on it.
	paths, rest := arrivalPaths(t, ta, cards, "Plugins", rowY, 20)
	for _, card := range cards {
		for i, at := range paths[card] {
			if math.Abs(float64(at-rest[card])) > 0.01 {
				t.Errorf("%s is %.2f dp from its place on the page in frame %d: the rows of cards are in their places at once where the processor draws the window", card, at-rest[card], i)
				break
			}
		}
	}
}
