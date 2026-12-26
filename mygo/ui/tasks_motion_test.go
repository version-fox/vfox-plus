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

// The tasks page and the dock are awake on touch (docs/en/dev/design-system.md#the-tasks-and-the-dock): a task enters the list from below and fades in,
// the stages and the wave of an installation that runs come with it and stay for a moment after it succeeded, the mark rings its check where it succeeded
// and shakes where it failed, the dock grows as a task begins and shrinks as the last one ends, and what moves rests after the tail of a touch, the
// tail of the desktop, with no frame after it. The tests of the other pages let the springs jump; these let them move, and step the clock 16 ms at a time,
// as the tests of the groups do (groups_motion_test.go).

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// taskFrame is the time between the frames of the window of the tests.
const taskFrame = 16 * time.Millisecond

// sceneTasks are the installations that a scene can run, in the order that the pictures queue them in.
var sceneTasks = []struct{ sdk, version string }{
	{"maven", "3.9.16"}, {"java", "21.0.9"}, {"nodejs", "24.11.1"}, {"python", "3.13.9"}, {"golang", "1.25.4"},
}

// taskScene is the application with the processes of the installations that it can run, which a test lets say what vfox says as it goes: a stage, a part of
// the download, the end.
type taskScene struct {
	*testApp
	processes map[string]*testsupport.FakeRunningProcess
	tasks     map[string]*state.VfoxTask
}

// newTaskScene starts the application, in a window of the width, 800 dp high, with the preferences.
func newTaskScene(t *testing.T, width int, preferences settings.AppSettings) *taskScene {
	t.Helper()
	runner := testsupport.FixtureRunner()
	c := &taskScene{processes: map[string]*testsupport.FakeRunningProcess{}, tasks: map[string]*state.VfoxTask{}}
	for _, each := range sceneTasks {
		process := testsupport.NewFakeRunningProcess()
		c.processes[each.sdk] = process
		runner.OnStart("install --yes "+each.sdk+"@"+each.version, func() *testsupport.FakeRunningProcess { return process })
	}
	c.testApp = newTestApp(t, runner, width, 800, settings.NewMemorySettingsStore(preferences))
	c.start()
	t.Cleanup(func() {
		for _, process := range c.processes {
			process.Exit(0)
		}
	})
	return c
}

// titleOf is the title that the row and the dock give the installation of sdk.
func titleOf(sdk string) string {
	for _, each := range sceneTasks {
		if each.sdk == sdk {
			return "Install " + sdk + "@" + each.version
		}
	}
	return sdk
}

// run queues the installation of sdk.
func (c *taskScene) run(sdk string) {
	c.t.Helper()
	for _, each := range sceneTasks {
		if each.sdk != sdk {
			continue
		}
		command, err := c.app.model().Cli.Install(each.sdk, each.version)
		if err != nil {
			c.t.Fatal(err)
		}
		c.tasks[sdk] = c.app.model().Run(command)
		return
	}
	c.t.Fatalf("no installation of %q", sdk)
}

// moves lets the springs move, as a person's desktop does.
func (c *taskScene) moves() { c.tester.SetPreferences(mui.Preferences{TextScale: 1}) }

// still lets the springs jump to their targets.
func (c *taskScene) still() {
	c.tester.SetPreferences(mui.Preferences{ReduceMotion: true, TextScale: 1})
}

// end ends the installation of sdk, with the output of its stages and the exit code, and waits for the application to say that it ended without drawing a frame:
// the next frame is the first that shows the end, so that the time that a test steps from it is the time since the task ended.
func (c *taskScene) end(sdk string, code int, stderr string) {
	c.t.Helper()
	process := c.processes[sdk]
	if code == 0 {
		process.WriteStdout("Preinstalling " + sdk + "...\n")
		process.WriteStdout("Verifying checksum 831a8591fe20c8243b1dbe7d71\n")
		process.WriteStdout("Unpacking /home/u/.vfox/cache/" + sdk + "/a.tar.gz...\n")
		process.WriteStdout("Install " + sdk + " success!\n")
	} else {
		process.WriteStderr(stderr + "\n")
	}
	process.Exit(code)
	want := state.TaskSucceeded
	if code != 0 {
		want = state.TaskFailed
	}
	deadline := time.Now().Add(10 * time.Second)
	for c.tasks[sdk].Status() != want {
		if time.Now().After(deadline) {
			c.t.Fatalf("timed out waiting for the end of %s", sdk)
		}
		time.Sleep(time.Millisecond)
	}
	c.runMain()
}

// downloading has the installation of sdk say that it downloads, and how far it has come.
func (c *taskScene) downloading(sdk string, percent int) {
	c.t.Helper()
	process := c.processes[sdk]
	process.WriteStdout("Preinstalling " + sdk + "...\n")
	process.WriteStderr(fmt.Sprintf("\rDownloading... %3d%% [===>  ]\r", percent))
	c.until("the download of "+sdk, func() bool { return c.tasks[sdk].Stage() == vfox.StageDownloading })
}

// wave is where the wave of the installation of sdk is in the last frame, and whether the page has one: the node that the wave makes is named by the task.
func (c *taskScene) wave(sdk string) (rect mui.Rect, ok bool) {
	for _, n := range c.nodes() {
		if n.Role == kit.RoleText && n.Name == titleOf(sdk) && n.Text == "" {
			return n.Rect, true
		}
	}
	return mui.Rect{}, false
}

// frame draws one frame, 16 ms after the one before it, and says what the registry knows of the window in it: a test that steps frame by frame goes by this, as
// the registry draws the frame that it collects.
func (c *taskScene) frame() []*kit.Node {
	c.t.Helper()
	return c.nodes()
}

// titleNode is the text of the title of the row of the installation of sdk in nodes, which the dock has as well when it shows it, or nil.
func rowTitleIn(nodes []*kit.Node, sdk string) *kit.Node {
	for _, n := range nodes {
		if n.Role == kit.RoleText && n.Text == titleOf(sdk) {
			return n
		}
	}
	return nil
}

// taskPlace is where the title of a row is in a frame: shown, as the poses of the row and of the list show it, and laid, as the layout gave it. They differ for as long
// as a row rises, glides or shakes and are the same where it is at rest, so that how far the pose still has a row from its place is what shown says more than laid.
type taskPlace struct {
	el          mui.Element
	shown, laid mui.Rect
}

// off is how far the pose of the row has its title from its place, in dp, down being the way that the rows give way to a row that comes.
func (p taskPlace) off() float64 { return float64(p.shown.Y - p.laid.Y) }

// now is where the title is in the frame that was drawn last, which its element tells without a frame being drawn: the frame that a scroll draws is read this way.
func (p taskPlace) now() taskPlace { return taskPlace{p.el, p.el.Bounds(), p.el.LayoutBounds()} }

// places draws a frame and says where the titles of the rows that the list has made are in it, by the name of the SDK, the first of them where the dock has the title as
// well. A row that comes is clear in the frame that shows it, and the registry gives a clear widget no rectangle, so that the places are the element's own; the rows that
// the list made beyond the edges of its view, to be reached by Tab, are in them too, and a test of what the window shows goes by where they are (inView).
func (c *taskScene) places() map[string]taskPlace {
	c.t.Helper()
	out := map[string]taskPlace{}
	for _, n := range c.frame() {
		if n.Role != kit.RoleText {
			continue
		}
		for _, each := range sceneTasks {
			if _, there := out[each.sdk]; !there && n.Text == titleOf(each.sdk) {
				out[each.sdk] = taskPlace{n.El, n.El.Bounds(), n.El.LayoutBounds()}
			}
		}
	}
	return out
}

// inView says whether the title lies, by its place in the layout, within a window that is height dp high.
func (p taskPlace) inView(height float32) bool {
	return p.laid.H > 0 && p.laid.Y+p.laid.H > 0 && p.laid.Y < height
}

// titleBox is where the title of the row of the installation of sdk shows in nodes, as the poses of its row and of the list show it; the test is over where the page
// has no such row.
func (c *taskScene) titleBox(nodes []*kit.Node, sdk string) mui.Rect {
	c.t.Helper()
	n := rowTitleIn(nodes, sdk)
	if n == nil {
		c.t.Fatalf("the page has no row of %s: %q", sdk, c.texts())
	}
	return n.El.Bounds()
}

// taskGreens is the darkest and the lightest of the pixels of box in img, in their green channel: the text of a title is the darkest, and the card that it is written
// on the lightest, the page being lighter than the card only where the box leaves it.
func taskGreens(img *image.RGBA, box mui.Rect) (darkest, lightest int) {
	b := img.Bounds()
	x0, x1 := max(int(math.Floor(float64(box.X))), b.Min.X), min(int(math.Ceil(float64(box.X+box.W))), b.Max.X)
	y0, y1 := max(int(math.Floor(float64(box.Y))), b.Min.Y), min(int(math.Ceil(float64(box.Y+box.H))), b.Max.Y)
	darkest, lightest = 255, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			g := int(img.Pix[img.PixOffset(x, y)+1])
			darkest, lightest = min(darkest, g), max(lightest, g)
		}
	}
	return darkest, lightest
}

// card is the card of the dock, which says what it shows by its name: the title, a comma and what it says of the task; or nil where the window has none.
func dockCardIn(nodes []*kit.Node, title string) *kit.Node {
	for _, n := range nodes {
		if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, title+",") {
			return n
		}
	}
	return nil
}

// copyOfWindow is a picture of the last frame that later frames leave as it is.
func (c *taskScene) copyOfWindow() *image.RGBA {
	img := c.tester.Image()
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}

// differs is how far the pixel at x, y is from the colour of the page, the largest difference of a channel.
func taskPixelOff(img *image.RGBA, x, y int, page [3]uint8) int {
	o := img.PixOffset(x, y)
	d := 0
	for i := range 3 {
		if v := int(img.Pix[o+i]) - int(page[i]); v > d {
			d = v
		} else if -v > d {
			d = -v
		}
	}
	return d
}

// pageColour is the colour of the page, which the window has above the first row of the list.
func taskPage(img *image.RGBA) [3]uint8 {
	o := img.PixOffset(900, 94)
	return [3]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2]}
}

// leftEdge is the first column from x0 to x1 where the window at y differs from the page by more than tol, or -1.
func taskLeftEdge(img *image.RGBA, y, x0, x1, tol int) int {
	page := taskPage(img)
	for x := x0; x < x1; x++ {
		if taskPixelOff(img, x, y, page) > tol {
			return x
		}
	}
	return -1
}

// strip is how much the window differs from the page in the strip of columns x0 to x1 from the line y0 to y1.
func taskStrip(img *image.RGBA, x0, x1, y0, y1 int) float64 {
	page := taskPage(img)
	total := 0.0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			total += float64(taskPixelOff(img, x, y, page))
		}
	}
	return total
}

// rests holds the window at rest: it asks for no frame, and in the next two seconds it draws none and makes no layer.
func (c *taskScene) rests(what string) {
	c.t.Helper()
	tester := c.tester
	layers, frames := tester.Stats().Layers, tester.Stats().Frames
	if tester.Animating() || tester.FrameRequested() {
		c.t.Errorf("%s: the window asks for frames (animating %v, frame requested %v)", what, tester.Animating(), tester.FrameRequested())
	}
	tester.Advance(time.Second)
	tester.Advance(time.Second)
	if got := tester.Stats().Frames - frames; got != 0 {
		c.t.Errorf("%s: %d frames were drawn in the two seconds after it", what, got)
	}
	if got := tester.Stats().Layers - layers; got != 0 {
		c.t.Errorf("%s: %d layers were made, and none may be: the desktop draws no transition", what, got)
	}
}

// after is how long after what woke the parts they have not yet rested: the burst of an entrance, the moment of full energy that a touch has and the tail of the
// desktop, and a second more.
const taskAfter = kit.EntranceBurst + kit.AwakeGrace + kit.DesktopTail + time.Second

// withTasks is the application on the page of the tasks, with a task that succeeded, whose springs move.
func tasksPage(t *testing.T) *taskScene {
	t.Helper()
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.moves()
	c.run("maven")
	c.end("maven", 0, "")
	c.openTasks()
	return c
}

// The row of a task that is queued after the page of the tasks was shown comes up into the list: it begins below its place, which it comes up to on the default
// spatial spring, and it is clear, and fades in on the default effects spring; and the row that was there gives way to it (TestTheRowsBelowARowThatIsQueuedGlideDownToGiveWayToIt).
// The row that comes is read by its title, as the poses of the row show it, and not by the edge of its card: the row that gives way is where the row that comes begins, so that
// the first row of the list has the edge of the row that goes for the first frames.
func TestARowQueuedAfterTheListWasShownRisesIntoItsPlaceAndFadesIn(t *testing.T) {
	c := tasksPage(t)
	c.settle()
	// maven is the only row, at the top of the list; the row that comes is above it, which gives way to it.
	layers := c.tester.Stats().Layers
	c.run("nodejs")
	c.runMain()
	const frames = 70
	var (
		tops       []float32 // the top of the title of the row that comes, as the poses show it
		darks      []int     // the darkest pixel in the box of that title
		alone      []bool    // whether the title of the row that gives way is below that box, so that what shows in it is the row that comes alone
		begins     *image.RGBA
		layersAt30 int
	)
	for i := range frames {
		nodes := c.frame()
		box, gives := c.titleBox(nodes, "nodejs"), c.titleBox(nodes, "maven")
		dark, _ := taskGreens(c.tester.Image(), box)
		tops, darks, alone = append(tops, box.Y), append(darks, dark), append(alone, gives.Y >= box.Y+box.H)
		if i == 0 {
			begins = c.copyOfWindow()
		}
		if i == 29 {
			layersAt30 = c.tester.Stats().Layers
		}
	}
	c.settle()
	place := c.titleBox(c.frame(), "nodejs")
	text, card := taskGreens(c.tester.Image(), place)
	// It begins below its place, and clear. Its card is 12 dp lower than it will be, and reaches below the card of the row that gives way, which shows where it showed in
	// that frame (and is below it altogether where the rows do not glide): the strip across its middle, from 9 to 29 dp under that card, is covered by no other row, and a row that
	// showed would draw its card there.
	if tops[0] < place.Y+6 {
		t.Errorf("the row begins at %.1f dp, %.1f dp below its place at %.1f: it should begin at least 6 dp below it (%d)", tops[0], tops[0]-place.Y, place.Y, pages.RowRise)
	}
	if got := taskStrip(begins, 600, 700, 185, 205); got != 0 {
		t.Errorf("the row shows in the frame that shows it: the strip of its card that no other row covers differs from the page by %.0f, and the row should be clear", got)
	}
	// It comes up, and each frame it is no further from its place than the one before it, but for the overshoot of its spring: no more than two dp past it.
	for i := 1; i < frames; i++ {
		if tops[i] > tops[i-1]+1 {
			t.Errorf("frame %d: the row went back from %.1f to %.1f dp", i, tops[i-1], tops[i])
		}
		if tops[i] < place.Y-2 {
			t.Errorf("frame %d: the row is at %.1f dp, more than two dp past its place at %.1f", i, tops[i], place.Y)
		}
	}
	if got := tops[frames-1]; math.Abs(float64(got-place.Y)) > 0.5 {
		t.Errorf("the row is at %.1f dp after %d frames, its place is %.1f", got, frames, place.Y)
	}
	// And it is not there in a single frame: a spring has it between its start and its place in several.
	between := 0
	for _, top := range tops {
		if top > place.Y+1 && top < tops[0]-1 {
			between++
		}
	}
	if between < 3 {
		t.Errorf("the row was seen between where it began and its place in %d frames only: %.1f", between, tops[:20])
	}
	// It fades in over several frames: the darkest pixel of its title goes from the card's to the text's, which is read where the title of the row that gives way is clear of
	// it, and does not go back; and the text is whole once the row is in its place.
	shows := func(i int) float64 { return max(0, float64(card-darks[i])/float64(card-text)) }
	fading, was := 0, 0.0
	for i := range frames {
		if !alone[i] {
			continue
		}
		if f := shows(i); f < was-0.05 {
			t.Errorf("frame %d: the title shows %.0f%% of itself, and showed %.0f%% a frame before: it faded back", i, 100*f, 100*was)
		} else {
			was = max(was, f)
			if f > 0.1 && f < 0.9 {
				fading++
			}
		}
	}
	if fading < 2 {
		t.Errorf("the title was seen between a tenth and nine tenths of itself in %d frames where it is clear of the row that gives way: it should fade in over several", fading)
	}
	if got := shows(frames - 1); got < 0.97 {
		t.Errorf("the title shows %.0f%% of itself after %d frames: it should be whole", 100*got, frames)
	}
	// The fade draws the row into a layer for as long as it fades (docs/en/dev/memory.md#motion-and-memory), a few frames, and none once it is in its place; the rows that
	// give way make none, as their glide is a pose.
	if made := layersAt30 - layers; made > 24 {
		t.Errorf("the row that came made %d layers in its first 30 frames: it should fade in a few", made)
	}
	if got := c.tester.Stats().Layers - layersAt30; got != 0 {
		t.Errorf("the row that came made %d layers after the first 30 frames: it is in its place, and none may be made", got)
	}
}

// A row that is queued with less motion is in its place at once, and the window draws no frame once it is.
func TestWithLessMotionARowQueuedAfterTheListWasShownIsInItsPlaceAtOnce(t *testing.T) {
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.run("maven")
	c.end("maven", 0, "")
	c.still()
	c.openTasks()
	c.run("nodejs")
	c.runMain()
	c.frame()
	c.frame()
	now := c.copyOfWindow()
	c.settle()
	final := c.copyOfWindow()
	if got := taskPixelsDiffer(now, final, image.Rect(0, 90, 1280, 230)); got > 0 {
		t.Errorf("with less motion the row that was queued is not in its place two frames after it came: %d pixels differ from where it comes to rest", got)
	}
	c.rests("the row is in its place")
}

// pixelsThatDiffer counts the pixels of r that differ between a and b.
func taskPixelsDiffer(a, b *image.RGBA, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			oa, ob := a.PixOffset(x, y), b.PixOffset(x, y)
			if !slices.Equal(a.Pix[oa:oa+4], b.Pix[ob:ob+4]) {
				n++
			}
		}
	}
	return n
}

// Only the row of an installation that runs has a wave: the row of one that waits has none, and neither has that of one that succeeded long ago.
func TestOnlyAnInstallationThatRunsHasAWaveInItsRow(t *testing.T) {
	c := tasksPage(t)
	c.run("nodejs")
	c.run("python")
	c.downloading("nodejs", 42)
	c.settle()
	c.frame()
	wave, ok := c.wave("nodejs")
	if !ok || wave.H != pages.WaveHeight || wave.W > pages.TaskWaveWidth || wave.W < 100 {
		t.Fatalf("the wave of the installation that runs is %v (shown: %v): it is %.0f dp high and at most %d wide", wave, ok, pages.WaveHeight, pages.TaskWaveWidth)
	}
	if _, ok := c.wave("python"); ok {
		t.Error("the row of an installation that waits has a wave")
	}
	if _, ok := c.wave("maven"); ok {
		t.Error("the row of an installation that succeeded long ago has a wave")
	}
}

// As an installation succeeds its wave stays for the afterglow, while the mark rings its check, and then folds away on a spring: the row after it glides up as it
// goes, which is not at once, and the window comes to rest.
func TestTheWaveOfAnInstallationStaysForTheAfterglowAndThenFoldsAway(t *testing.T) {
	c := tasksPage(t)
	c.run("nodejs")
	c.downloading("nodejs", 42)
	c.settle()
	below := func(nodes []*kit.Node) float32 {
		if n := rowTitleIn(nodes, "maven"); n != nil {
			return n.Rect.Y
		}
		return -1
	}
	was := below(c.frame())

	c.end("nodejs", 0, "")
	var heights, follows []float32
	for range 170 {
		nodes := c.frame()
		h := float32(-1)
		for _, n := range nodes {
			if n.Role == kit.RoleText && n.Name == titleOf("nodejs") && n.Text == "" {
				h = n.Rect.H
			}
		}
		heights, follows = append(heights, h), append(follows, below(nodes))
	}
	// It is there for the afterglow, within a frame or two of it, and gone a second after.
	stays := int(pages.Afterglow / taskFrame)
	for i := 0; i < stays-3; i++ {
		if heights[i] != pages.WaveHeight || math.Abs(float64(follows[i]-was)) > 0.01 {
			t.Fatalf("frame %d (%d ms after the task ended): the wave is %.0f dp high and the row after it moved by %.1f dp; it should stay for %v", i, i*16, heights[i], follows[i]-was, pages.Afterglow)
		}
	}
	if heights[stays+60] >= 0 {
		t.Errorf("the wave is still in the row %d ms after the task ended", (stays+60)*16)
	}
	// The row after it glides up on a spring: it moves in several frames, none of them back, and ends where it is with no wave at all.
	end := follows[len(follows)-1]
	if was-end < pages.WaveHeight-2 {
		t.Errorf("the row after it moved up by %.1f dp as the wave folded, which is %.0f dp high", was-end, pages.WaveHeight)
	}
	moving := 0
	for i := stays - 3; i < len(follows); i++ {
		if follows[i] > follows[i-1]+0.01 {
			t.Errorf("frame %d: the row after the wave went down, from %.1f to %.1f", i, follows[i-1], follows[i])
		}
		if follows[i] < was-0.5 && follows[i] > end+0.5 {
			moving++
		}
	}
	if moving < 3 {
		t.Errorf("the row after the wave was seen between its places in %d frames only: it should glide on a spring (%.1f)", moving, follows[stays-3:stays+25])
	}
	c.tester.Advance(taskAfter)
	c.rests("the wave has folded away and the tail is over")
}

// A task that runs holds its row awake as long as it runs, however long; once it ended the afterglow, the rings of its mark and the tail of the desktop go by,
// and the window rests.
func TestATaskThatRunsKeepsItsRowAwakeUntilItEnds(t *testing.T) {
	c := tasksPage(t)
	c.run("nodejs")
	c.downloading("nodejs", 42)
	c.tester.Advance(30 * time.Second)
	frames := c.tester.Stats().Frames
	c.tester.Advance(time.Second)
	if got := c.tester.Stats().Frames - frames; got < 20 || got > 64 {
		t.Errorf("an installation that runs has %d frames in a second after half a minute: it should hold its row awake", got)
	}
	c.end("nodejs", 0, "")
	c.tester.Advance(pages.Afterglow + taskAfter)
	c.rests("the installation ended and the tail is over")
}

// A page of tasks that all ended moves as it is shown and for the tail of what touched it, and then rests: no frame, no timer and nothing that animates.
func TestAPageOfEndedTasksRestsAfterItsEntranceAndTheTail(t *testing.T) {
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.moves()
	c.run("maven")
	c.end("maven", 0, "")
	c.run("java")
	c.end("java", 1, "Error: version 21.0.9 of java is not in the list of the plugin")
	c.openTasks()
	c.tester.Advance(taskAfter + pages.Afterglow)
	c.rests("the page is shown and the tail is over")
}

// The pointer that is over a row wakes it: the mark, and the rest of what moves in it, are drawn while the pointer is there, and rest the tail after it left.
func TestAPointerOverARowWakesItAndItRestsAfterTheTail(t *testing.T) {
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.moves()
	c.run("maven")
	c.end("maven", 0, "")
	c.openTasks()
	c.tester.Advance(taskAfter)
	c.rests("before the pointer comes")

	title := rowTitleIn(c.frame(), "maven")
	if title == nil {
		t.Fatalf("the page has no row of maven: %q", c.texts())
	}
	over := mui.Point{X: title.Rect.X + 40, Y: title.Rect.Y + 10}
	c.tester.MoveTo(over)
	frames := c.tester.Stats().Frames
	c.tester.Advance(time.Second)
	if got := c.tester.Stats().Frames - frames; got < 10 {
		t.Errorf("the pointer is over the row and %d frames were drawn in a second: the row is not awake", got)
	}
	c.tester.Advance(5 * time.Second)
	frames = c.tester.Stats().Frames
	c.tester.Advance(time.Second)
	if got := c.tester.Stats().Frames - frames; got < 10 {
		t.Errorf("the pointer is still over the row and %d frames were drawn in a second: the pointer holds the row awake", got)
	}
	c.tester.MoveTo(mui.Point{X: 640, Y: 780})
	c.tester.Advance(taskAfter)
	c.rests("the pointer left and the tail is over")
}

// A window that is hidden, or that is not the one in use, stops the row at once, whatever runs in it.
func TestAHiddenWindowStopsARunningRowAtOnce(t *testing.T) {
	c := tasksPage(t)
	c.run("nodejs")
	c.downloading("nodejs", 42)
	c.tester.Advance(3 * time.Second)
	c.tester.SetWindowHidden(true)
	// The frame that the row asked for before the window was hidden may still be due, which a window that is hidden holds and a tester draws; the row stops with it.
	c.tester.Advance(50 * time.Millisecond)
	frames := c.tester.Stats().Frames
	c.tester.Advance(2 * time.Second)
	if got := c.tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn in two seconds in a window that is hidden", got)
	}
	c.tester.SetWindowHidden(false)
	frames = c.tester.Stats().Frames
	c.tester.Advance(time.Second)
	if got := c.tester.Stats().Frames - frames; got < 10 {
		t.Errorf("%d frames were drawn in the second after the window was back: the installation that runs should go on", got)
	}
}

// The row of a task that fails shakes once, which a person sees in the edge of its card: it is pulled to the one side and to the other, each time less, and comes to
// rest where it was, and the window rests once the afterglow and the tail are over.
func TestTheRowOfATaskThatFailsShakesOnceAndTheWindowRests(t *testing.T) {
	c := tasksPage(t)
	c.run("java")
	c.runMain()
	c.settle()
	row := rowTitleIn(c.frame(), "java")
	if row == nil {
		t.Fatalf("the page has no row of java: %q", c.texts())
	}
	y := int(row.Rect.Y) + 10
	edge := func() int { return taskLeftEdge(c.tester.Image(), y, 100, 400, 2) }
	base := edge()
	if base < 100 {
		t.Fatalf("the row of java has no left edge at %d dp", y)
	}
	for range 20 {
		c.frame()
		if got := edge(); got != base {
			t.Fatalf("the row is pulled to %d from %d before its task failed", got, base)
		}
	}
	c.end("java", 1, "Error: version 21.0.9 of java is not in the list of the plugin")
	var edges []int
	for range 90 {
		c.frame()
		edges = append(edges, edge())
	}
	left, right := slices.Min(edges)-base, slices.Max(edges)-base
	if left > -1 || right < 1 {
		t.Errorf("the row swung from %d to %d dp: it should be pulled to both sides by one dp or more (%v)", left, right, edges[:30])
	}
	if left < -2*pages.RowShake || right > 2*pages.RowShake {
		t.Errorf("the row swung from %d to %d dp: no kick pulls it more than %d dp", left, right, pages.RowShake)
	}
	quiet := 0
	for _, e := range edges[45:] {
		if e == base {
			quiet++
		}
	}
	if quiet != len(edges[45:]) {
		t.Errorf("the row was not at rest again after 720 ms: %v", edges[45:])
	}
	c.tester.Advance(pages.Afterglow + taskAfter)
	c.rests("the task failed, the afterglow and the tail are over")
}

// With less motion the row of a task that fails does not shake, and the wave goes with the task.
func TestWithLessMotionTheRowOfATaskThatFailsStandsStill(t *testing.T) {
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.run("maven")
	c.end("maven", 0, "")
	c.still()
	c.openTasks()
	c.run("java")
	c.runMain()
	c.settle()
	row := rowTitleIn(c.frame(), "java")
	y := int(row.Rect.Y) + 10
	base := taskLeftEdge(c.tester.Image(), y, 100, 400, 2)
	c.end("java", 1, "Error: version 21.0.9 of java is not in the list of the plugin")
	for i := range 60 {
		c.frame()
		if got := taskLeftEdge(c.tester.Image(), y, 100, 400, 2); got != base {
			t.Fatalf("frame %d: with less motion the row is pulled to %d from %d as its task fails", i, got, base)
		}
	}
	if _, ok := c.wave("java"); ok {
		t.Error("with less motion the wave stays after the task ended")
	}
	c.rests("less motion, and the task failed")
}

// The dock comes in from below as a task begins: its card is at the bottom of the window, below where it stays, and rises to its place on a spring; and it goes
// the same way after the afterglow, saying that the task is done meanwhile: it holds its place, and slides down out of the window.
func TestTheDockGrowsAsATaskBeginsAndShrinksAfterTheAfterglow(t *testing.T) {
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.moves()
	c.app.shell.destination.Set(destProjects)
	c.settle()
	layers := c.tester.Stats().Layers
	c.run("nodejs")
	c.runMain()
	title := titleOf("nodejs")
	var tops []float32
	for range 50 {
		if n := dockCardIn(c.frame(), title); n != nil && n.Rect.H > 0 {
			tops = append(tops, n.Rect.Y)
		}
	}
	if len(tops) < 40 {
		t.Fatalf("the dock was seen in %d frames of 50", len(tops))
	}
	c.settle()
	place := dockCardIn(c.frame(), title).Rect.Y
	if tops[1] < place+30 {
		t.Errorf("the dock begins at %.1f dp, %.1f dp below its place at %.1f: it should come in from the bottom edge", tops[1], tops[1]-place, place)
	}
	between := 0
	for i := 1; i < len(tops); i++ {
		if tops[i] > tops[i-1]+0.01 {
			t.Errorf("frame %d: the dock went down, from %.1f to %.1f dp", i, tops[i-1], tops[i])
		}
		if tops[i] < place-4 {
			t.Errorf("frame %d: the dock is at %.1f dp, more than four dp above its place at %.1f", i, tops[i], place)
		}
		if tops[i] > place+1 && tops[i] < tops[1]-1 {
			between++
		}
	}
	if between < 4 {
		t.Errorf("the dock was seen between where it began and its place in %d frames only: it should come in on a spring (%.1f)", between, tops[:20])
	}
	if got := tops[len(tops)-1]; math.Abs(float64(got-place)) > 0.01 {
		t.Errorf("the dock is at %.2f dp after 50 frames, its place is %.2f", got, place)
	}

	// It ends: the card says that it is done for the afterglow, in the same place, and then goes down.
	c.downloading("nodejs", 42)
	c.settle()
	c.end("nodejs", 0, "")
	var goes []float32
	for range 130 {
		nodes := c.frame()
		if n := dockCardIn(nodes, title); n != nil && n.Rect.H > 0 {
			goes = append(goes, n.Rect.Y)
		} else {
			goes = append(goes, -1)
		}
	}
	stays := int(pages.Afterglow / taskFrame)
	for i := 0; i < stays-3; i++ {
		if math.Abs(float64(goes[i]-place)) > 0.01 {
			t.Fatalf("frame %d: the dock is at %.1f dp, %.1f dp from where it stays while it says that the task is done", i, goes[i], goes[i]-place)
		}
	}
	gone := slices.IndexFunc(goes[stays:], func(y float32) bool { return y < 0 })
	if gone < 0 || gone > 40 {
		t.Fatalf("the dock does not go within 640 ms of the afterglow: %.1f", goes[stays-3:])
	}
	for i := stays; i < stays+gone-1; i++ {
		if goes[i] < goes[i-1]-0.01 {
			t.Errorf("frame %d: the dock came back up, from %.1f to %.1f", i, goes[i-1], goes[i])
		}
	}
	if slides := goes[stays+gone-2] - place; slides < 40 {
		t.Errorf("the dock slid down %.1f dp before it was gone: it should go out of the window, whose bottom is %.0f dp below its place", slides, 800-place)
	}
	if got := c.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the dock made %d layers as it came and went: the desktop draws no transition", got)
	}
	c.tester.Advance(taskAfter)
	c.rests("the dock has gone and the tail is over")
}

// The dock does not change its height where its task ends well, however its buttons change: the Cancel button, which is the largest of them, goes; and a task that
// fails folds the wave of the dock away on a spring, and the card, which is at the bottom, comes down with it.
func TestTheCardOfTheDockKeepsItsHeightWhereTheTaskEndsAndFoldsItsWaveWhereItFails(t *testing.T) {
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.moves()
	c.app.shell.destination.Set(destProjects)
	c.settle()
	c.run("nodejs")
	c.downloading("nodejs", 42)
	c.settle()
	running := dockCardIn(c.frame(), titleOf("nodejs"))
	c.end("nodejs", 0, "")
	done := dockCardIn(c.frame(), titleOf("nodejs"))
	if running == nil || done == nil || running.Rect.H != done.Rect.H || running.Rect.Y != done.Rect.Y {
		t.Fatalf("the card was %v while the task ran and is %v as it is done: it should keep its place and height", running.Rect, done.Rect)
	}

	c.run("java")
	c.runMain()
	c.settle()
	c.downloading("java", 42)
	c.settle()
	was := dockCardIn(c.frame(), titleOf("java")).Rect.Y
	c.end("java", 1, "Error: version 21.0.9 of java is not in the list of the plugin")
	var tops []float32
	for range 60 {
		if n := dockCardIn(c.frame(), "Install java@21.0.9 failed"); n != nil {
			tops = append(tops, n.Rect.Y)
		} else {
			t.Fatalf("the dock has no card that says that java failed: %q", c.texts())
		}
	}
	end := tops[len(tops)-1]
	if end-was < pages.WaveHeight-2 {
		t.Errorf("the card came down by %.1f dp as the wave folded: the wave is %.0f dp high", end-was, pages.WaveHeight)
	}
	moving := 0
	for i := 1; i < len(tops); i++ {
		if tops[i] < tops[i-1]-0.01 {
			t.Errorf("frame %d: the card went up, from %.1f to %.1f dp", i, tops[i-1], tops[i])
		}
		if tops[i] > was+0.5 && tops[i] < end-0.5 {
			moving++
		}
	}
	if moving < 4 {
		t.Errorf("the card was seen between its places in %d frames only: the wave should fold on a spring (%.1f)", moving, tops[:20])
	}
}

// The snack bar that says that a task is done keeps above the dock while the dock takes room, and goes down with it as it folds away after the afterglow: it is not
// dropped onto the card where the card begins to go.
func TestTheSnackBarOfATaskThatIsDoneGlidesDownWithTheDockThatFoldsAway(t *testing.T) {
	c := newTaskScene(t, 1280, settings.DefaultSettings())
	c.moves()
	c.app.shell.destination.Set(destProjects)
	c.settle()
	c.run("nodejs")
	c.runMain()
	c.downloading("nodejs", 42)
	c.settle()
	c.end("nodejs", 0, "")
	var snacks []float32
	together := 0
	for i := range 130 {
		nodes := c.frame()
		var snack, dock *kit.Node
		for _, n := range nodes {
			if n.Role == kit.RoleText && strings.HasSuffix(n.Text, ": done") {
				snack = n
			}
			if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, titleOf("nodejs")+",") && n.Rect.H > 0 {
				dock = n
			}
		}
		if snack == nil {
			continue
		}
		snacks = append(snacks, snack.Rect.Y)
		if dock != nil {
			together++
			if bottom := snack.Rect.Y + snack.Rect.H; bottom > dock.Rect.Y {
				t.Fatalf("frame %d: the snack bar is down to %.1f dp, over the card of the dock, which begins at %.1f", i, bottom, dock.Rect.Y)
			}
		}
	}
	if together < 80 {
		t.Fatalf("the snack bar and the dock were shown together in %d frames", together)
	}
	most, moved := float32(0), 0
	for i := 1; i < len(snacks); i++ {
		if d := snacks[i] - snacks[i-1]; d > 0.5 {
			moved++
			most = max(most, d)
		} else if d < -0.5 {
			t.Errorf("snack frame %d: the snack bar went up, from %.1f to %.1f dp", i, snacks[i-1], snacks[i])
		}
	}
	if moved < 6 || most > 40 {
		t.Errorf("the snack bar went down in %d frames, by %.1f dp at the most in one: it should glide with the dock, which is %.0f dp high", moved, most, 94.0)
	}
}
