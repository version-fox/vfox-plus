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

// The pages of the plugins of the phone are awake as they are touched (docs/en/dev/design-system.md#awake-on-touch), as those of the
// desktop are: the rows of the list of the plugins, of the registry, of the versions installed and of those to download settle in one
// after another as a page is shown, the rows of a tab come from the side that the tab is on, and none of it asks for a frame once it has
// settled. The tests step the clock 16 ms at a time and read where the rows are, as the box that they are drawn in has them.

import (
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// pluginPaths steps the clock 16 ms at a time for thirty frames, and says where each of the rows was in each of them, as `place` reads it
// of the box that it is drawn in, from that of the part of the page that does not come in on its turn (ref); and where each is once the
// springs have settled.
func pluginPaths(t *testing.T, root *Root, tt *ui.Tester, rows []string, ref string, place func(ui.Rect) float32) (paths map[string][]float32, rest map[string]float32, layers []int) {
	t.Helper()
	const frames = 30
	// The rows are the items of the lists that have the names (or, where there is none, the texts); the box that an element is drawn in
	// has the pose that it comes in with, which is what the registry of the widgets does not have (it has where each was laid out).
	elements := map[string]ui.Element{}
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleListItem && n.El.Valid() {
			elements[n.Name] = n.El
		}
	}
	box := func(row string) (ui.Rect, bool) {
		if el, ok := elements[row]; ok {
			return el.Bounds(), true
		}
		return tt.Find(row)
	}
	sample := func(into func(row string, at float32)) {
		anchor, ok := tt.Find(ref)
		if !ok {
			t.Fatalf("the frame does not show %q; it shows %q", ref, tt.Texts())
		}
		for _, row := range rows {
			box, ok := box(row)
			if !ok {
				t.Fatalf("the frame does not show %q; it shows %q", row, tt.Texts())
			}
			into(row, place(box)-place(anchor))
		}
	}
	paths = map[string][]float32{}
	for range frames {
		sample(func(row string, at float32) { paths[row] = append(paths[row], at) })
		before := tt.Stats().Layers
		tt.Advance(16 * time.Millisecond)
		layers = append(layers, tt.Stats().Layers-before)
	}
	tt.Advance(2 * time.Second)
	rest = map[string]float32{}
	sample(func(row string, at float32) { rest[row] = at })
	return paths, rest, layers
}

// pluginNoLayers says that no layer was made from frame `from` of those that pluginPaths stepped: the rows move by their pose, which draws
// none. The page of a plugin that is pushed slides in a layer of the router for its first frames (routerSlide), and what moves in it makes
// that layer again: the frames after it are the rows' alone.
func pluginNoLayers(t *testing.T, layers []int, from int, what string) {
	t.Helper()
	made := 0
	for _, n := range layers[from:] {
		made += n
	}
	if made != 0 {
		t.Errorf("%s: %d layers were made from frame %d on (by frame: %v): the rows move by their pose, which draws none", what, made, from, layers)
	}
}

// routerSlide is the number of frames in which the router slides a page that is pushed, in its layer, at 16 ms a frame.
const routerSlide = 10

// pluginStagger says that the rows came in one after another: each starts `from` dp from its place, comes nearer to it from one frame to
// the next until it is there (a spatial spring goes past its end by the little that its damping lets it), is seen between its places, and
// the one before is nearer to its place than the one after in every frame, as it set off first.
func pluginStagger(t *testing.T, rows []string, paths map[string][]float32, rest map[string]float32, from float32) {
	t.Helper()
	size := float32(math.Abs(float64(from)))
	for _, row := range rows {
		path := paths[row]
		// The frame that shows a row has the spring one step on: the row is on the side that it comes from, and most of the way off.
		if first := path[0] - rest[row]; first*from <= 0 || math.Abs(float64(first)) > float64(size)+0.6 || math.Abs(float64(first)) < float64(size)*0.6 {
			t.Errorf("%s starts %.1f dp from its place in the frame that shows it, want about %.1f: %.1f", row, first, from, path)
		}
		between, nearest, arrived := 0, size, false
		for i, at := range path {
			off := float32(math.Abs(float64(at - rest[row])))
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
	for i := range paths[rows[0]] {
		for j := 1; j < len(rows); j++ {
			before := float32(math.Abs(float64(paths[rows[j-1]][i] - rest[rows[j-1]])))
			after := float32(math.Abs(float64(paths[rows[j]][i] - rest[rows[j]])))
			if after < before-0.3 {
				t.Errorf("frame %d: %s is %.1f dp from its place and %s, which set off before it, %.1f", i, rows[j], after, rows[j-1], before)
			}
		}
	}
}

// pluginQuiet says that the window asks for no frame once the rows are in their places, and that none were drawn after. The tails of the
// motion are over after 3 s; the reads of the page that are still on their way, which a clock that does not wait for them leaves behind,
// end in a frame or two of the time of the computer, and the window is quiet once they have.
func pluginQuiet(t *testing.T, tt *ui.Tester, what string) {
	t.Helper()
	tt.Advance(3 * time.Second)
	deadline := time.Now().Add(5 * time.Second)
	for tt.Animating() || tt.FrameRequested() {
		if time.Now().After(deadline) {
			t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, tt.Animating(), tt.FrameRequested())
			return
		}
		time.Sleep(10 * time.Millisecond)
		tt.Advance(time.Second)
	}
	frames := tt.Stats().Frames
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn after the rows were in their places", what, got)
	}
}

func boxY(r ui.Rect) float32 { return r.Y }
func boxX(r ui.Rect) float32 { return r.X }

func TestThePluginsOfThePhoneSettleInOneAfterAnother(t *testing.T) {
	fake := newSDKFake(t)
	fake.Inventory = sdkInventoryFixture()
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabToolchain)
	tt := sdkWindow(t, root)
	sdkWaitText(t, tt, "2 versions")
	rows := []string{"go", "java"}
	paths, rest, layers := pluginPaths(t, root, tt, rows, "Add plugin", boxY)
	// They rise from kit.StaggerRise dp below their places.
	pluginStagger(t, rows, paths, rest, kit.StaggerRise)
	pluginNoLayers(t, layers, 0, "the list of the plugins")
	pluginQuiet(t, tt, "the list of the plugins")
}

func TestTheVersionsOfAPluginComeInFromTheEndAndTheOptionsToo(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkWaitText(t, tt, "1.21.0")
	rows := []string{"1.21.0", "1.22.0"}
	paths, rest, layers := pluginPaths(t, root, tt, rows, "Add version", boxX)
	// They come from the end, which is the side that the page of a plugin comes from.
	pluginStagger(t, rows, paths, rest, 24)
	pluginNoLayers(t, layers, routerSlide, "the versions of the plugin")
	pluginQuiet(t, tt, "the versions of the plugin")
	// The options are after the versions: what they hold comes from the end too, and the versions that are gone back to come from the start.
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkWaitText(t, tt, "Module mirror")
	options, rest, layers := pluginPaths(t, root, tt, []string{"Module mirror"}, "Add version", boxX)
	pluginStagger(t, []string{"Module mirror"}, options, rest, 24)
	pluginNoLayers(t, layers, 0, "the options of the plugin")
	if err := tt.Click("Versions (2)"); err != nil {
		t.Fatalf("Click(Versions (2)): %v", err)
	}
	sdkWaitText(t, tt, "1.21.0")
	paths, rest, layers = pluginPaths(t, root, tt, rows, "Add version", boxX)
	pluginStagger(t, rows, paths, rest, -24)
	pluginNoLayers(t, layers, 0, "the versions of the plugin that the options gave way to")
	pluginQuiet(t, tt, "the tabs of the plugin")
}

func TestThePagesOfThePluginsOfThePhoneAreInTheirPlacesAtOnceWhereTheSystemAsksForLessMotion(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkWaitText(t, tt, "1.21.0")
	at := func() map[string]ui.Rect {
		found := map[string]ui.Rect{}
		for _, text := range []string{"1.21.0", "1.22.0", "Add version"} {
			box, ok := tt.Find(text)
			if !ok {
				t.Fatalf("the frame does not show %q; it shows %q", text, tt.Texts())
			}
			found[text] = box
		}
		return found
	}
	before := at()
	tt.Advance(2 * time.Second)
	for text, box := range at() {
		if before[text] != box {
			t.Errorf("%s is at %+v in the frame that shows it, and at %+v at rest: it moved where nothing moves", text, before[text], box)
		}
	}
	pluginQuiet(t, tt, "the page of the plugin, where nothing moves")
}

// pixelOf is the colour of the frame at a point, in dp: the windows of the tests draw at a scale of 1.
func pixelOf(tt *ui.Tester, x, y float32) [3]uint8 {
	c := tt.Image().RGBAAt(int(x), int(y))
	return [3]uint8{c.R, c.G, c.B}
}

// buttonBox is the box that the button called name is drawn in.
func buttonBox(t *testing.T, root *Root, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleButton && n.Name == name && n.El.Valid() {
			return n.El.Bounds()
		}
	}
	t.Fatalf("no button %q; the frame shows %q", name, tt.Texts())
	return ui.Rect{}
}

func TestTheButtonThatUsesAVersionIsFilledAcrossOnThePhone(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkWaitText(t, tt, "Use globally")
	sdkSettle(tt)
	box := buttonBox(t, root, tt, "Use globally")
	left, right, mid := box.X+2, box.X+box.W-2, box.Y+box.H/2
	// The colour that the button has, which the fill is over.
	was := pixelOf(tt, left, mid)
	layers := tt.Stats().Layers
	if err := tt.Click("Use globally"); err != nil {
		t.Fatalf("Click(Use globally): %v", err)
	}
	// front is how many of the points along the button, from its start, are of the colour of the fill.
	var fronts []int
	full, swapped, of := 0, 0, 0
	for i := 0; i < 200 && swapped == 0; i++ {
		fill, columns := pixelOf(tt, left, mid), 0
		of = 0
		for x := left; x <= right; x += 6 {
			of++
			if fill != was && pixelOf(tt, x, mid) == fill {
				columns++
			}
		}
		fronts = append(fronts, columns)
		// The button is there, to be filled, until the row shows the work in its place.
		if !sdkHasText(tt, "Use globally") {
			swapped = i + 1
		}
		if full == 0 && columns == of {
			full = i + 1
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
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
	if made := tt.Stats().Layers - layers; made != 0 {
		t.Errorf("%d layers were made as the button was filled: the fill is a clip, which draws none", made)
	}
}

func TestTheMarkOfTheVersionInUseIsStampedOnOnThePhone(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkWaitText(t, tt, "Global")
	sdkSettle(tt)
	// The mark that the version in use comes with is in its place from the start: the page arrives as a whole, and not mark by mark.
	whole, ok := tt.Find("Global")
	if !ok {
		t.Fatalf("the frame does not show the mark; it shows %q", tt.Texts())
	}
	if err := tt.Click("Use globally"); err != nil {
		t.Fatalf("Click(Use globally): %v", err)
	}
	sdkWait(t, tt, "the task to use the version is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	fake.mu.Lock()
	fake.Tasks[0].Status = remote.TaskSucceeded
	fake.Inventory.Installed.Value[0].Current = "1.21.0"
	fake.mu.Unlock()
	root.Service().Refresh()
	// The width of the mark as it is drawn, in each frame from the one that shows it on the other row.
	var sizes []float32
	for i := 0; i < 600 && len(sizes) < 30; i++ {
		tt.Frame()
		if box, ok := tt.Find("Global"); ok && (len(sizes) > 0 || math.Abs(float64(box.W-whole.W)) > 0.3) {
			sizes = append(sizes, box.W)
		}
		time.Sleep(time.Millisecond)
	}
	if len(sizes) < 30 {
		t.Fatalf("the mark did not come to the version that is in use: %.1f", sizes)
	}
	// It starts at half of its size, grows through the sizes between, goes a little past its own on the spring, and settles on it.
	if sizes[0] > whole.W*0.8 {
		t.Errorf("the mark starts %.1f dp wide, want about %.1f: %.1f", sizes[0], whole.W*0.5, sizes)
	}
	most, between := float32(0), 0
	for _, size := range sizes {
		most = max(most, size)
		if size > whole.W*0.6 && size < whole.W-0.3 {
			between++
		}
	}
	if between < 2 {
		t.Errorf("the mark was seen between its sizes in %d frames only: %.1f", between, sizes)
	}
	if most <= whole.W+0.1 || most > whole.W*1.25 {
		t.Errorf("the mark goes to %.1f dp, which is not the little past %.1f that a stamp gives: %.1f", most, whole.W, sizes)
	}
	if last := sizes[len(sizes)-1]; math.Abs(float64(last-whole.W)) > 0.05 {
		t.Errorf("the mark settles at %.2f dp, want %.2f", last, whole.W)
	}
	// The snack bar that says that the work is done stays for a few seconds, which it asks for frames for.
	tt.Advance(10 * time.Second)
	pluginQuiet(t, tt, "the mark of the version in use")
}

// downloadFake is the computer of the versions to download of go, none of which is installed: 1.26.0 to 1.23.0.
func downloadFake(t *testing.T) *sdkFake {
	t.Helper()
	fake := sdkDetailFake(t)
	fake.Versions["go"] = []remote.AvailableVersion{{Version: "1.26.0"}, {Version: "1.25.0"}, {Version: "1.24.0"}, {Version: "1.23.0"}}
	return fake
}

func TestTheVersionsToDownloadRiseAsTheyAreListedOnThePhone(t *testing.T) {
	fake := downloadFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
	sdkWaitText(t, tt, "1.26.0")
	rows := []string{"1.26.0", "1.25.0", "1.24.0", "1.23.0"}
	paths, rest, layers := pluginPaths(t, root, tt, rows, "4 versions", boxY)
	pluginStagger(t, rows, paths, rest, kit.StaggerRise)
	pluginNoLayers(t, layers, routerSlide, "the versions to download")
	pluginQuiet(t, tt, "the versions to download")
}

// rowTag is the text of the tag called label in the row of the version that the window shows, which the frame shows once, as the row has
// it. The page under the one that shows may list the same version (the page of the plugin lists what is installed), and its rows are in the
// frame though they are not shown: their boxes in the frame are empty (Rect), while their elements keep the bounds that they had. Neither
// such a row nor a tag of it is the one that the window shows.
func rowTag(root *Root, tt *ui.Tester, row, label string) (ui.Element, bool) {
	all := nodes(root, tt)
	for _, item := range all {
		if item.Role != kit.RoleListItem || item.Name != row || !item.El.Valid() || item.Rect.W <= 0 {
			continue
		}
		box := item.El.Bounds()
		for _, n := range all {
			if n.Role != kit.RoleText || n.Text != label || !n.El.Valid() || n.Rect.W <= 0 {
				continue
			}
			if b := n.El.Bounds(); b.Y >= box.Y && b.Y+b.H <= box.Y+box.H {
				return n.El, true
			}
		}
	}
	return ui.Element{}, false
}

func TestTheRowOfAVersionBecomesTheProgressAndThenTheCheckOnThePhone(t *testing.T) {
	fake := downloadFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
	sdkWaitText(t, tt, "1.26.0")
	sdkSettle(tt)
	if err := tt.Click("Install"); err != nil {
		t.Fatalf("Click(Install): %v", err)
	}
	// The buttons give way to the progress, which comes in from the end: its cancel button is the part that is alone in the row.
	var xs []float32
	for i := 0; i < 600 && len(xs) < 24; i++ {
		tt.Frame()
		if box, ok := tt.Find("Cancel"); ok {
			xs = append(xs, box.X)
		}
		time.Sleep(time.Millisecond)
	}
	if len(xs) < 24 {
		t.Fatalf("the row did not show the progress: %.1f; the frame shows %q", xs, tt.Texts())
	}
	rest := xs[len(xs)-1]
	if from := xs[0] - rest; from < 24*0.6 || from > 24+0.6 {
		t.Errorf("the progress starts %.1f dp from its place, want about 24: %.1f", from, xs)
	}
	for i := 1; i < len(xs); i++ {
		if xs[i] > xs[i-1]+0.05 && xs[i-1]-rest > 1.5 {
			t.Errorf("frame %d: the progress went back to %.1f, from %.1f: %.1f", i, xs[i], xs[i-1], xs)
			break
		}
	}
	// The work ends, and the version is listed as installed: its check is stamped on, from half of its size.
	fake.mu.Lock()
	fake.Tasks[0].Status = remote.TaskSucceeded
	fake.Inventory.Installed.Value[0].Versions = append(fake.Inventory.Installed.Value[0].Versions, "1.26.0")
	fake.mu.Unlock()
	root.Service().Refresh()
	var (
		sizes []float32
		check ui.Element
		have  bool
	)
	for i := 0; i < 600 && len(sizes) < 30; i++ {
		if !have {
			check, have = rowTag(root, tt, "1.26.0", "Installed")
			if !have {
				time.Sleep(time.Millisecond)
				continue
			}
		}
		sizes = append(sizes, check.Bounds().W)
		tt.Frame()
	}
	if len(sizes) < 30 {
		t.Fatalf("the version was not listed as installed: %.1f; the frame shows %q", sizes, tt.Texts())
	}
	last := sizes[len(sizes)-1]
	if sizes[0] > last*0.8 {
		t.Errorf("the check starts %.1f dp wide, want about %.1f: %.1f", sizes[0], last*0.5, sizes)
	}
	most := slices.Max(sizes)
	if most <= last+0.1 || most > last*1.25 {
		t.Errorf("the check goes to %.1f dp, which is not the little past %.1f that a stamp gives: %.1f", most, last, sizes)
	}
	tt.Advance(10 * time.Second)
	pluginQuiet(t, tt, "the row of a version that was installed")
}

func TestTheCardsOfTheRegistryOfThePhoneRiseOneAfterAnother(t *testing.T) {
	f := availNewComputer(t)
	f.inventory = pluginRegistry()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	root.App().SelectTab(app.TabToolchain)
	settle(tt)
	root.App().Push(app.Page{Kind: app.PagePlugins})
	availWaitText(t, tt, "rust")
	rows := []string{"rust", "zig"}
	paths, rest, layers := pluginPaths(t, root, tt, rows, "Add from source", boxY)
	pluginStagger(t, rows, paths, rest, kit.StaggerRise)
	pluginNoLayers(t, layers, routerSlide, "the cards of the registry")
	pluginQuiet(t, tt, "the cards of the registry")
}

func TestTheMenuOfTheButtonThatAddsAVersionHangsFromTheButtonOnThePhone(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkWaitText(t, tt, "Add version")
	sdkSettle(tt)
	chevron := buttonBox(t, root, tt, "More ways to add")
	if err := tt.Click("More ways to add"); err != nil {
		t.Fatalf("Click(More ways to add): %v", err)
	}
	sdkWaitText(t, tt, "Download a version…")
	sdkSettle(tt)
	// The menu hangs below the part of the button that opened it, as the menus of the kit do: it grows from there (kit's
	// TestAMenuGrowsFromWhereItMeetsItsAnchor), which the windows that the processor draws do not show.
	for _, entry := range []string{"Download a version…", "Link one on this computer…", "Install by name…"} {
		box, ok := tt.Find(entry)
		if !ok {
			t.Errorf("the menu does not show %q; the frame shows %q", entry, tt.Texts())
			continue
		}
		if box.Y < chevron.Y+chevron.H-1 {
			t.Errorf("%s is at y %.1f, above the end of the button that opened the menu, at %.1f", entry, box.Y, chevron.Y+chevron.H)
		}
		// The menu is as wide as its entries, and the window keeps it in: it is under the button where it fits, and not away from it.
		if box.X > chevron.X+chevron.W {
			t.Errorf("%s starts at x %.1f, past the end of the button that opened the menu, at %.1f", entry, box.X, chevron.X+chevron.W)
		}
	}
}

// pluginPageCase is a page of the plugins that the budgets of the frames measure, and the window that it is made in.
type pluginPageCase struct {
	name string
	open func(t *testing.T) *ui.Tester
}

// pluginPageCases are the pages of the plugins whose rows come in as they are opened: the list, the versions of a plugin, the versions
// to download and the registry.
func pluginPageCases() []pluginPageCase {
	return []pluginPageCase{
		{"the list of the plugins", func(t *testing.T) *ui.Tester {
			fake := newSDKFake(t)
			fake.Inventory = sdkInventoryFixture()
			root := sdkRoot(t, fake)
			root.App().SelectTab(app.TabToolchain)
			tt := sdkWindow(t, root)
			sdkWaitText(t, tt, "2 versions")
			return tt
		}},
		// The overview below a page that is pushed over it asks the computer for what it shows, and it is the page that the test waits for: the
		// computer answers the overview in the milliseconds that the page takes to show, or after them, and what the overview does as it
		// is answered (its refresh icon comes to rest) would fall in the frames that are measured, or after them, where a frame at rest
		// must allocate nothing and the window is not at rest yet. The test waits for those answers too, and not for any frame of the clock.
		{"the versions of a plugin", func(t *testing.T) *ui.Tester {
			root := sdkRoot(t, sdkDetailFake(t))
			tt := sdkWindow(t, root)
			root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
			sdkWaitText(t, tt, "1.21.0")
			sdkWaitPageOfGoRead(t, root, tt)
			waitOverviewLoaded(t, root, tt)
			return tt
		}},
		{"the versions to download", func(t *testing.T) *ui.Tester {
			root := sdkRoot(t, downloadFake(t))
			tt := sdkWindow(t, root)
			root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
			sdkWaitText(t, tt, "1.26.0")
			waitOverviewLoaded(t, root, tt)
			return tt
		}},
		{"the registry", func(t *testing.T) *ui.Tester {
			f := availNewComputer(t)
			f.inventory = pluginRegistry()
			root := availRoot(t, f)
			tt := newTester(t, root, 480, 900)
			root.App().SelectTab(app.TabToolchain)
			settle(tt)
			root.App().Push(app.Page{Kind: app.PagePlugins})
			availWaitText(t, tt, "rust")
			return tt
		}},
	}
}

// The frames of the pages of the plugins as their rows come in cost no more than those of the pages that are shown without it (the
// budgets of docs/en/dev/design-system.md#motion): at the median 8 ms and at the 95th percentile 16 ms, in a window of the phone's size
// that the processor draws. A frame in which the rows move paints them, and one in which nothing moves paints nothing, so what a page costs
// at rest is no measure of what it costs as its rows come in: the budgets are the numbers, and where a frame, at the median or at the
// 95th percentile, is over, it is not by more than 2.5 times what the same frames cost where the rows do not come in (they have the slide
// of the page in them in both): a machine that is slower than the one that the budgets were set on, a runner of CI or a machine that
// other work keeps busy, is slower at the page as the rows do not come in as well, and the motion is not what costs. The budgets are held
// to frames that the counters of the coverage do not slow down (frametime.Skip), as those of the other pages are, and stretch by as many
// times as the processors are fewer than four (frametime.ProcessorsNow), as theirs do.
func TestTheFramesOfThePagesOfThePluginsOfThePhoneAreWithinTheBudgets(t *testing.T) {
	frametime.Skip(t)
	const frames, built, attempts = 30, 3, 5
	// The frames in which rows move cost more on fewer than four processors, and those in which they do not, which they are held beside,
	// cost much the same (frametime.ProcessorsNow), so the budgets stretch by as many times as the processors are fewer than four.
	processors := frametime.ProcessorsNow()
	median, p95, ratio := time.Duration(processors*float64(8*time.Millisecond)), time.Duration(processors*float64(16*time.Millisecond)), 2.5
	share := func(times []time.Duration, of float64) time.Duration {
		sorted := slices.Clone(times)
		slices.Sort(sorted)
		return sorted[min(len(sorted)-1, int(float64(len(sorted))*of))]
	}
	type costs struct{ median, p95 time.Duration }
	for _, c := range pluginPageCases() {
		t.Run(c.name, func(t *testing.T) {
			run := func(arrival bool) costs {
				defer pages.SetArrival(arrival)()
				tt := c.open(t)
				var times []time.Duration
				for i := range frames {
					start := time.Now()
					tt.Advance(16 * time.Millisecond)
					tt.Image()
					if i >= built {
						times = append(times, time.Since(start))
					}
				}
				return costs{share(times, 0.5), share(times, 0.95)}
			}
			var moves, still costs
			for attempt := range attempts {
				now, was := run(true), run(false)
				if attempt == 0 || now.p95 < moves.p95 {
					moves, still = now, was
				}
				if moves.median <= median/2 && moves.p95 <= p95/2 {
					break
				}
			}
			t.Logf("a frame costs %.2f ms at the median and %.2f ms at the 95th percentile as its rows come in, %.2f and %.2f where they do not (the budgets are %v and %v, stretched %.2f times for the %d processors)",
				float64(moves.median)/1e6, float64(moves.p95)/1e6, float64(still.median)/1e6, float64(still.p95)/1e6, median, p95, processors, runtime.GOMAXPROCS(0))
			if moves.median > median && float64(moves.median) > ratio*float64(still.median) {
				t.Errorf("a frame costs %v at the median (budget %v), more than %.1f times the %v that it costs where the rows do not come in", moves.median, median, ratio, still.median)
			}
			if moves.p95 > p95 && float64(moves.p95) > ratio*float64(still.p95) {
				t.Errorf("a frame costs %v at the 95th percentile (budget %v), more than %.1f times the %v that it costs where the rows do not come in", moves.p95, p95, ratio, still.p95)
			}
		})
	}
}

// The files of the code of the motion of the pages of the plugins and of the plan, which the budgets of the allocations of a frame hold to
// none (docs/en/dev/design-system.md#the-plugins-in-motion).
var motionFiles = []string{"/ui/pages/toolchain_motion.go", "/ui/pages/dialog_steps.go"}

// The code of the motion of the pages of the plugins allocates nothing of its own in a frame (docs/en/dev/design-system.md#the-plugins-in-motion):
// no line of it allocates in the frames in which the rows move, and a window at rest allocates nothing in a frame.
func TestTheMotionOfThePagesOfThePluginsOfThePhoneAllocatesNothingOfItsOwnInAFrame(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	for _, c := range pluginPageCases() {
		t.Run(c.name, func(t *testing.T) {
			// frames is what a frame allocates while the rows are on their way and what one allocates at rest.
			frames := func(arrival bool) (moving, rest float64) {
				defer pages.SetArrival(arrival)()
				tt := c.open(t)
				for range 3 {
					tt.Advance(16 * time.Millisecond)
				}
				drawn := tt.Stats().Frames
				moving = testing.AllocsPerRun(10, func() { tt.Advance(16 * time.Millisecond) })
				// The pass in which the rows come in draws a frame in each step, or what it measures is not their motion. The other says what a
				// frame costs where the page comes in alone, which is only logged, and may draw fewer: each frame that the test drew while it
				// waited for the computer moved the clock on, so that the entrance of the page can be near its end as the steps begin.
				if got := tt.Stats().Frames - drawn; arrival && got < 11 {
					t.Fatalf("the page is not on its way: %d frames were drawn in 11 steps", got)
				}
				tt.Advance(10 * time.Second)
				rest = testing.AllocsPerRun(40, func() { tt.Advance(0) })
				return moving, rest
			}
			// The window is not the only thing that allocates in the process: the services of the tests that ran before go on in the background,
			// and what they allocate in the meantime is counted too. The least of three is the window's.
			best := func(arrival bool) (moving, rest float64) {
				moving, rest = math.Inf(1), math.Inf(1)
				for range 3 {
					m, r := frames(arrival)
					moving, rest = min(moving, m), min(rest, r)
				}
				return moving, rest
			}
			with, atRest := best(true)
			without, _ := best(false)
			t.Logf("allocations per frame: %.0f as the rows come in, %.0f where they do not, %.0f at rest", with, without, atRest)
			if atRest != 0 {
				t.Errorf("a frame of the window at rest allocates %.0f times", atRest)
			}
			// The rows come in inside the page that the router slides in, which is a layer that is painted again in each frame in which
			// something in it moves: the toolkit paints what a row holds again, and an avatar hashes its name and fills its shape each time
			// (kit.Avatar), a few objects for each row in view. That is the toolkit's, and no line of the code of the motion allocates in
			// these frames, which is what is held here.
			ta := c.open(t)
			for range 3 {
				ta.Advance(16 * time.Millisecond)
			}
			before := ta.Stats().Frames
			sites := testsupport.Allocations(func() {
				for range 6 {
					ta.Advance(16 * time.Millisecond)
				}
			})
			if drawn := ta.Stats().Frames - before; drawn < 6 || sites.Total() == 0 {
				t.Fatalf("the frames of the page were not recorded: %d drawn, %d allocations", drawn, sites.Total())
			}
			if own := sites.In(motionFiles...); len(own) > 0 {
				t.Errorf("the code of the motion allocated in the frames in which the rows moved: %v", own)
			}
		})
	}
}
