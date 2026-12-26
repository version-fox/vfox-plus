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

// The list of the tasks and the dock of the phone are awake on touch (docs/en/dev/design-system.md#the-tasks-and-the-dock), as the desktop's are: a task
// enters the list from below, the stages and the wave of an installation that runs stay for a moment after it succeeded, the mark rings its check where it
// succeeded and shakes where it failed, the dock grows as a task begins and shrinks as the last one ends, and what moves rests after the tail of a finger,
// three seconds, with no frame after it. The tests step the clock 16 ms at a time and read the registry and the pixels of the frame, as the tests of the
// desktop do (mygo/ui/tasks_motion_test.go); a task changes on the computer that the app is paired with, and the first frame that shows it is the first of
// the time that is stepped.

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// tmFrame is the time between the frames of the window of the tests.
const tmFrame = 16 * time.Millisecond

// tmAfter is how long after what woke the parts they have not yet rested: the burst of an entrance, the moment of full energy that a touch has and the tail of a
// finger, and a second more.
const tmAfter = kit.EntranceBurst + kit.AwakeGrace + kit.PhoneTail + time.Second

// tmTask is an installation of the tests.
func tmTask(id int, sdk string, status string, percent float64) remote.Task {
	task := tsTask(id, remote.OperationInstall, sdk, "1."+sdk, status)
	if percent >= 0 {
		task.Progress, task.Stage = &percent, "download"
	}
	return task
}

// tmWindow is the list of the tasks of a computer that has tasks, in a window of 360 by 800 dp whose springs move, unless still says that the phone asks for less
// motion.
func tmWindow(t *testing.T, still bool, tasks ...remote.Task) (*tsFake, *Root, *ui.Tester) {
	t.Helper()
	f := tsNewFake(t)
	f.tsSetTasks(tasks...)
	root := tsRoot(t, f)
	root.App().SetSession(root.seen)
	if !root.App().Push(app.Page{Kind: app.PageTasks}) {
		t.Fatal("the list of tasks was refused")
	}
	tt := newTesterWith(t, root, 360, 800, ui.TesterOptions{ReduceMotion: still, Preferences: ui.Preferences{TextScale: 1, ReduceMotion: still}})
	if len(tasks) > 0 {
		tsWaitText(t, tt, "Install "+tasks[0].Sdk+"@"+tasks[0].Version)
	}
	tsSettle(tt)
	return f, root, tt
}

// tmNodes draws one frame, 16 ms after the one before it, and says what the registry knows of the window in it.
func tmNodes(root *Root, tt *ui.Tester) []*kit.Node { return root.env.Reg.Snapshot(tt.Frame) }

// tmUntil draws frames until ok holds of what the registry knows of one, and returns that frame's nodes: the first frame of the time that a test goes on to step.
func tmUntil(t *testing.T, root *Root, tt *ui.Tester, what string, ok func(nodes []*kit.Node) bool) []*kit.Node {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		nodes := tmNodes(root, tt)
		if ok(nodes) {
			return nodes
		}
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %s; the frame shows %q", what, tt.Texts())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// tmTitle is the text of the title of the row of the task in nodes, or nil.
func tmTitle(nodes []*kit.Node, task remote.Task) *kit.Node {
	for _, n := range nodes {
		if n.Role == kit.RoleText && n.Text == "Install "+task.Sdk+"@"+task.Version {
			return n
		}
	}
	return nil
}

// tmRow is the node of the row of the task in nodes, whose box is the card of the row, or nil.
func tmRow(nodes []*kit.Node, task remote.Task) *kit.Node {
	for _, n := range nodes {
		if n.Role == kit.RoleListItem && strings.HasPrefix(n.Name, "Install "+task.Sdk+"@"+task.Version) {
			return n
		}
	}
	return nil
}

// tmWave is the node that the wave of the task makes, which the page names by the task, or nil.
func tmWave(nodes []*kit.Node, task remote.Task) *kit.Node {
	for _, n := range nodes {
		if n.Role == kit.RoleText && n.Name == "Install "+task.Sdk+"@"+task.Version && n.Text == "" {
			return n
		}
	}
	return nil
}

// tmCopy is a picture of the last frame that later frames leave as it is.
func tmCopy(tt *ui.Tester) *image.RGBA {
	img := tt.Image()
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}

// tmPageColour is the colour of the page, which the window has above the first row of the list.
func tmPageColour(img *image.RGBA) [3]uint8 {
	o := img.PixOffset(300, 60)
	return [3]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2]}
}

// tmOff is how far the pixel at x, y is from the colour of the page, the largest difference of a channel.
func tmOff(img *image.RGBA, x, y int, page [3]uint8) int {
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

// tmLeftEdge is the first column from x0 to x1 where the window at y differs from the page by more than tol, or -1.
func tmLeftEdge(img *image.RGBA, y, x0, x1, tol int) int {
	page := tmPageColour(img)
	for x := x0; x < x1; x++ {
		if tmOff(img, x, y, page) > tol {
			return x
		}
	}
	return -1
}

// tmStrip is how much the window differs from the page in the strip of columns x0 to x1 from the line y0 to y1.
func tmStrip(img *image.RGBA, x0, x1, y0, y1 int) float64 {
	page := tmPageColour(img)
	total := 0.0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			total += float64(tmOff(img, x, y, page))
		}
	}
	return total
}

// tmRests holds the window at rest: it asks for no frame, and in the next two seconds it draws none.
func tmRests(t *testing.T, tt *ui.Tester, what string) {
	t.Helper()
	frames := tt.Stats().Frames
	if tt.Animating() || tt.FrameRequested() {
		t.Errorf("%s: the window asks for frames (animating %v, frame requested %v)", what, tt.Animating(), tt.FrameRequested())
	}
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn in the two seconds after it", what, got)
	}
}

// A task that is queued after the list was shown rises into it: the row begins below its place, comes up to its place on the default spatial spring and lands, and
// makes a layer for as long as it fades and none once it is in its place. The row is read by its title, as it shows, and not by the first line of pixels of the row:
// the row that it displaces glides down from the place that it had (pages.RowGlide) and is drawn over it, so that the edge of the row that comes is not to be found in the
// picture. The row that comes is not given the glide of the rows beside it, which would have it come down from above them: it rises from below its place, as it did before the
// rows glided. The fade is read where nothing covers the row (TestARowQueuedUnderTheTasksThatRunFadesInWhereNothingCoversIt).
func TestARowQueuedAfterTheListWasShownRisesIntoItsPlaceAndFadesIn(t *testing.T) {
	done := tmTask(2, "maven", remote.TaskSucceeded, -1)
	f, root, tt := tmWindow(t, false, done)
	layers := tt.Stats().Layers
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	f.tsSetTasks(running, done)
	root.Service().Refresh()
	nodes := tmUntil(t, root, tt, "the row of the task that was queued", func(nodes []*kit.Node) bool { return tmTitle(nodes, running) != nil })
	// below is how far under its place the title of the row shows in each frame in which the list has laid the row out: the list makes the row in one frame, and
	// places it in the next.
	var below []float32
	var layersAt30 int
	for i := range 70 {
		if spot := tgSpots(nodes, running)[running.ID]; spot.placed {
			below = append(below, spot.shown-spot.laid)
		}
		nodes = tmNodes(root, tt)
		if i == 29 {
			layersAt30 = tt.Stats().Layers
		}
	}
	if len(below) < 60 {
		t.Fatalf("the list laid the row out in %d of 70 frames only", len(below))
	}
	if below[0] < 6 {
		t.Errorf("the row begins %+.1f dp from its place, below it being positive: it should begin at least 6 dp below it (%d), and never above it, as the rows that glide come from above", below[0], pages.RowRise)
	}
	for i := 1; i < len(below); i++ {
		if below[i] > below[i-1]+1 {
			t.Errorf("frame %d: the row went back from %.1f to %.1f dp below its place", i, below[i-1], below[i])
		}
		if below[i] < -2 {
			t.Errorf("frame %d: the row is %.1f dp past its place, which is more than the two dp that the spring goes past it", i, -below[i])
		}
	}
	if got := below[len(below)-1]; math.Abs(float64(got)) > 0.2 {
		t.Errorf("the row is %.1f dp from its place after 70 frames", got)
	}
	between := 0
	for _, b := range below {
		if b > 1 && b < below[0]-1 {
			between++
		}
	}
	if between < 3 {
		t.Errorf("the row was seen between where it began and its place in %d frames only: %.1f", between, below[:20])
	}
	if made := layersAt30 - layers; made > 24 {
		t.Errorf("the row that came made %d layers in its first 30 frames: it should fade in a few", made)
	}
	if got := tt.Stats().Layers - layersAt30; got != 0 {
		t.Errorf("the row that came made %d layers after the first 30 frames: it is in its place, and none may be made", got)
	}
}

// The row of a task that is queued while another one runs comes in under it, where nothing covers it and no row below it glides: it begins clear, fades in and is
// whole as it lands. This is where the fade of the row is read in the picture; where the row comes above the others, those that give way to it are drawn over it
// for the first frames.
func TestARowQueuedUnderTheTasksThatRunFadesInWhereNothingCoversIt(t *testing.T) {
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	f, root, tt := tmWindow(t, false, running)
	// The strip is what lies under the card of the row that runs, which nothing but the row that comes is drawn in, and it holds the card from where it begins, under
	// its place, to where it lands.
	card := tmRow(tmNodes(root, tt), running)
	if card == nil {
		t.Fatalf("the window shows no row of the task that runs: %q", tt.Texts())
	}
	from := int(card.Rect.Y + card.Rect.H)
	to := from + 100
	queued := tmTask(7, "python", remote.TaskQueued, -1)
	f.tsSetTasks(running, queued)
	root.Service().Refresh()
	tmUntil(t, root, tt, "the row of the task that was queued", func(nodes []*kit.Node) bool { return tmTitle(nodes, queued) != nil })
	var masses []float64
	for range tgFrames {
		masses = append(masses, tmStrip(tmCopy(tt), 280, 340, from, to))
		tmNodes(root, tt)
	}
	tsSettle(tt)
	full := tmStrip(tmCopy(tt), 280, 340, from, to)
	if full == 0 {
		t.Fatalf("the card of the row at its place shows nothing in the strip from %d to %d dp", from, to)
	}
	first := slices.IndexFunc(masses, func(m float64) bool { return m > 0 })
	if first < 0 || first > 3 {
		t.Fatalf("the row that was queued is first seen in frame %d (masses %.0f)", first, masses[:6])
	}
	if masses[first] > 0.6*full {
		t.Errorf("the row shows %.0f%% of itself as it begins: it should be clear", 100*masses[first]/full)
	}
	for i := first + 1; i < len(masses); i++ {
		if masses[i] < masses[i-1]-0.02*full {
			t.Errorf("frame %d: the row faded from %.0f%% to %.0f%% of itself as it came", i, 100*masses[i-1]/full, 100*masses[i]/full)
		}
		if masses[i] > 1.05*full {
			t.Errorf("frame %d: the row shows %.0f%% of itself, more than it does at rest", i, 100*masses[i]/full)
		}
	}
	if got := masses[len(masses)-1]; math.Abs(got-full) > 0.01*full {
		t.Errorf("the row shows %.0f%% of itself after %d frames", 100*got/full, tgFrames)
	}
}

// With less motion a row that is queued is in its place at once, and the window draws no frame once it is.
func TestWithLessMotionARowQueuedAfterTheListWasShownIsInItsPlaceAtOnce(t *testing.T) {
	done := tmTask(2, "maven", remote.TaskSucceeded, -1)
	f, root, tt := tmWindow(t, true, done)
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	f.tsSetTasks(running, done)
	root.Service().Refresh()
	tmUntil(t, root, tt, "the row of the task that was queued", func(nodes []*kit.Node) bool { return tmTitle(nodes, running) != nil })
	tmNodes(root, tt)
	now := tmCopy(tt)
	tsSettle(tt)
	final := tmCopy(tt)
	diff := 0
	for y := 66; y < 240; y++ {
		for x := range 360 {
			o := now.PixOffset(x, y)
			if !slices.Equal(now.Pix[o:o+4], final.Pix[o:o+4]) {
				diff++
			}
		}
	}
	if diff > 0 {
		t.Errorf("with less motion the row that was queued is not in its place two frames after it came: %d pixels differ from where it comes to rest", diff)
	}
	tmRests(t, tt, "the row is in its place")
}

// Only the row of an installation that runs has a wave: the row of one that waits has none, and neither has that of one that succeeded long ago.
func TestOnlyAnInstallationThatRunsHasAWaveInItsRow(t *testing.T) {
	running, queued, done := tmTask(6, "nodejs", remote.TaskRunning, 0.42), tmTask(5, "python", remote.TaskQueued, -1), tmTask(2, "maven", remote.TaskSucceeded, -1)
	_, root, tt := tmWindow(t, false, running, queued, done)
	nodes := tmNodes(root, tt)
	wave := tmWave(nodes, running)
	if wave == nil {
		t.Fatalf("the installation that runs has no wave: %q", tt.Texts())
	}
	// It shares the line of a phone with the stages, and is what is left of it.
	if wave.Rect.H != pages.WaveHeight || wave.Rect.W > pages.TaskWaveWidth || wave.Rect.W < 60 {
		t.Fatalf("the wave of the installation that runs is %v: it is %.0f dp high and between 60 and %d wide", wave.Rect, pages.WaveHeight, pages.TaskWaveWidth)
	}
	if tmWave(nodes, queued) != nil {
		t.Error("the row of an installation that waits has a wave")
	}
	if tmWave(nodes, done) != nil {
		t.Error("the row of an installation that succeeded long ago has a wave")
	}
}

// As an installation succeeds its wave stays for the afterglow, while the mark rings its check, and then folds away on a spring: the row after it glides up as it goes,
// which is not at once, and the window comes to rest.
func TestTheWaveOfAnInstallationStaysForTheAfterglowAndThenFoldsAway(t *testing.T) {
	running, done := tmTask(6, "nodejs", remote.TaskRunning, 0.42), tmTask(2, "maven", remote.TaskSucceeded, -1)
	f, root, tt := tmWindow(t, false, running, done)
	below := func(nodes []*kit.Node) float32 {
		if n := tmTitle(nodes, done); n != nil {
			return n.Rect.Y
		}
		return -1
	}
	was := below(tmNodes(root, tt))
	f.tsSetStatus(6, remote.TaskSucceeded)
	root.Service().Refresh()
	var heights, follows []float32
	record := func(nodes []*kit.Node) {
		h := float32(-1)
		if n := tmWave(nodes, running); n != nil {
			h = n.Rect.H
		}
		heights, follows = append(heights, h), append(follows, below(nodes))
	}
	record(tmUntil(t, root, tt, "the end of the task", func(nodes []*kit.Node) bool {
		return slices.ContainsFunc(nodes, func(n *kit.Node) bool { return n.Role == kit.RoleText && n.Text == "Done" && n.Rect.Y < 130 })
	}))
	for range 169 {
		record(tmNodes(root, tt))
	}
	stays := int(pages.Afterglow / tmFrame)
	for i := 0; i < stays-3; i++ {
		if heights[i] != pages.WaveHeight || math.Abs(float64(follows[i]-was)) > 0.01 {
			t.Fatalf("frame %d (%d ms after the task ended): the wave is %.0f dp high and the row after it moved by %.1f dp; it should stay for %v", i, i*16, heights[i], follows[i]-was, pages.Afterglow)
		}
	}
	if heights[stays+60] >= 0 {
		t.Errorf("the wave is still in the row %d ms after the task ended", (stays+60)*16)
	}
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
	tt.Advance(tmAfter)
	tmRests(t, tt, "the wave has folded away and the tail is over")
}

// A task that runs holds its row awake as long as it runs, however long; once it ended the afterglow, the rings of its mark and the tail of a finger go by, and the
// window rests.
func TestATaskThatRunsKeepsItsRowAwakeUntilItEnds(t *testing.T) {
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	f, root, tt := tmWindow(t, false, running)
	tt.Advance(30 * time.Second)
	frames := tt.Stats().Frames
	tt.Advance(time.Second)
	if got := tt.Stats().Frames - frames; got < 20 || got > 64 {
		t.Errorf("an installation that runs has %d frames in a second after half a minute: it should hold its row awake", got)
	}
	f.tsSetStatus(6, remote.TaskSucceeded)
	root.Service().Refresh()
	tsWaitText(t, tt, "Done")
	tt.Advance(pages.Afterglow + tmAfter)
	tmRests(t, tt, "the installation ended and the tail is over")
}

// A page of tasks that all ended moves as it is shown and for the tail of what touched it, three seconds for a finger, and then rests.
func TestAPageOfEndedTasksRestsAfterItsEntranceAndTheTail(t *testing.T) {
	failed := tmTask(3, "java", remote.TaskFailed, -1)
	failed.ErrorMessage = "version 21.0.9 of java is not in the list of the plugin"
	_, _, tt := tmWindow(t, false, failed, tmTask(2, "maven", remote.TaskSucceeded, -1))
	tt.Advance(tmAfter + pages.Afterglow)
	tmRests(t, tt, "the page is shown and the tail is over")
}

// A window that is hidden stops a running row at once, whatever runs in it, and it goes on where it was when the window is back.
func TestAHiddenWindowStopsARunningRowAtOnce(t *testing.T) {
	_, _, tt := tmWindow(t, false, tmTask(6, "nodejs", remote.TaskRunning, 0.42))
	tt.Advance(3 * time.Second)
	tt.SetWindowHidden(true)
	// The frame that the row asked for before the window was hidden may still be due, which a window that is hidden holds and a tester draws; the row stops with it.
	tt.Advance(50 * time.Millisecond)
	frames := tt.Stats().Frames
	tt.Advance(2 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn in two seconds in a window that is hidden", got)
	}
	tt.SetWindowHidden(false)
	frames = tt.Stats().Frames
	tt.Advance(time.Second)
	if got := tt.Stats().Frames - frames; got < 10 {
		t.Errorf("%d frames were drawn in the second after the window was back: the installation that runs should go on", got)
	}
}

// The row of a task that fails shakes once, which a person sees in the edge of its card: it is pulled to the one side and to the other, each time less, and comes to
// rest where it was, and the window rests once the afterglow and the tail are over.
func TestTheRowOfATaskThatFailsShakesOnceAndTheWindowRests(t *testing.T) {
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	f, root, tt := tmWindow(t, false, running)
	y := int(tmTitle(tmNodes(root, tt), running).Rect.Y) + 10
	edge := func() int { return tmLeftEdge(tt.Image(), y, 4, 100, 2) }
	base := edge()
	if base < 4 {
		t.Fatalf("the row has no left edge at %d dp", y)
	}
	for range 20 {
		tmNodes(root, tt)
		if got := edge(); got != base {
			t.Fatalf("the row is pulled to %d from %d before its task failed", got, base)
		}
	}
	failed := running
	failed.Status, failed.ErrorMessage = remote.TaskFailed, "checksum mismatch"
	f.tsSetTasks(failed)
	root.Service().Refresh()
	var edges []int
	tmUntil(t, root, tt, "the failure", func(nodes []*kit.Node) bool {
		edges = append(edges, edge())
		return slices.ContainsFunc(nodes, func(n *kit.Node) bool {
			return n.Role == kit.RoleText && n.Text == "Failed" || strings.HasPrefix(n.Text, "Failed")
		})
	})
	edges = edges[len(edges)-1:]
	for range 90 {
		tmNodes(root, tt)
		edges = append(edges, edge())
	}
	left, right := slices.Min(edges)-base, slices.Max(edges)-base
	if left > -1 || right < 1 {
		t.Errorf("the row swung from %d to %d dp: it should be pulled to both sides by one dp or more (%v)", left, right, edges[:30])
	}
	if left < -2*pages.RowShake || right > 2*pages.RowShake {
		t.Errorf("the row swung from %d to %d dp: no kick pulls it more than %d dp", left, right, pages.RowShake)
	}
	for _, e := range edges[45:] {
		if e != base {
			t.Errorf("the row was not at rest again after 720 ms: %v", edges[45:])
			break
		}
	}
	tt.Advance(pages.Afterglow + tmAfter)
	tmRests(t, tt, "the task failed, the afterglow and the tail are over")
}

// With less motion the row of a task that fails does not shake, and the wave goes with the task.
func TestWithLessMotionTheRowOfATaskThatFailsStandsStill(t *testing.T) {
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	f, root, tt := tmWindow(t, true, running)
	y := int(tmTitle(tmNodes(root, tt), running).Rect.Y) + 10
	base := tmLeftEdge(tt.Image(), y, 4, 100, 2)
	failed := running
	failed.Status, failed.ErrorMessage = remote.TaskFailed, "checksum mismatch"
	f.tsSetTasks(failed)
	root.Service().Refresh()
	for i := range 90 {
		nodes := tmNodes(root, tt)
		if got := tmLeftEdge(tt.Image(), y, 4, 100, 2); got != base {
			t.Fatalf("frame %d: with less motion the row is pulled to %d from %d as its task fails", i, got, base)
		}
		if i > 40 && tmWave(nodes, running) != nil {
			t.Fatal("with less motion the wave stays after the task ended")
		}
		time.Sleep(time.Millisecond)
	}
	tmRests(t, tt, "less motion, and the task failed")
}

// tmDock is the card of the dock that says what it says of the task, or nil: its name is the title, a comma and the line under it.
func tmDock(nodes []*kit.Node, title string) *kit.Node {
	for _, n := range nodes {
		if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, title+",") && n.Rect.H > 0 {
			return n
		}
	}
	return nil
}

// tmDockWindow is the toolchain of a computer that has the tasks, once the toolchain has loaded and is at rest, whose dock shows its task, in a window of 360 by 800 dp.
func tmDockWindow(t *testing.T, tasks ...remote.Task) (*sdkFake, *Root, *ui.Tester) {
	t.Helper()
	fake := newSDKFake(t)
	fake.Inventory = sdkInventoryFixture()
	fake.Tasks = tasks
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabToolchain)
	tt := newTesterWith(t, root, 360, 800, ui.TesterOptions{Preferences: ui.Preferences{TextScale: 1}})
	// A page that loads moves, so the tab is read first.
	sdkWaitText(t, tt, "2 versions")
	sdkSettle(tt)
	return fake, root, tt
}

// tmTasks changes the tasks that the computer has, and has the phone read them.
func tmTasks(root *Root, fake *sdkFake, tasks ...remote.Task) {
	fake.mu.Lock()
	fake.Tasks = tasks
	fake.mu.Unlock()
	root.Service().Refresh()
}

// The dock comes in from below as a task begins: its card is at the bottom of the window, below where it stays, and rises to its place on a spring; and it goes the same
// way after the afterglow, saying that the task is done meanwhile: it holds its place, and slides down out of the window.
func TestTheDockGrowsAsATaskBeginsAndShrinksAfterTheAfterglow(t *testing.T) {
	f, root, tt := tmDockWindow(t)
	layers := tt.Stats().Layers
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	title := "Install nodejs@1.nodejs"
	tmTasks(root, f, running)
	var tops []float32
	tmUntil(t, root, tt, "the dock", func(nodes []*kit.Node) bool { return tmDock(nodes, title) != nil })
	for range 50 {
		if n := tmDock(tmNodes(root, tt), title); n != nil {
			tops = append(tops, n.Rect.Y)
		}
	}
	tsSettle(tt)
	place := tmDock(tmNodes(root, tt), title).Rect.Y
	if len(tops) < 40 || tops[1] < place+30 {
		t.Fatalf("the dock begins at %.1f dp (seen in %d frames of 50), %.1f dp below its place at %.1f: it should come in from the bottom edge", tops[:3], len(tops), tops[1]-place, place)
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
	running.Status = remote.TaskSucceeded
	tmTasks(root, f, running)
	var goes []float32
	record := func(nodes []*kit.Node) {
		if n := tmDock(nodes, title); n != nil {
			goes = append(goes, n.Rect.Y)
		} else {
			goes = append(goes, -1)
		}
	}
	record(tmUntil(t, root, tt, "the dock to say that it is done", func(nodes []*kit.Node) bool {
		return slices.ContainsFunc(nodes, func(n *kit.Node) bool { return n.Role == kit.RoleButton && n.Name == title+", Done" })
	}))
	for range 129 {
		record(tmNodes(root, tt))
	}
	stays := int(pages.Afterglow / tmFrame)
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
	if slides := goes[stays+gone-2] - place; slides < 30 {
		t.Errorf("the dock slid down %.1f dp before it was gone: it should go out of the window, whose bottom is %.0f dp below its place", slides, 800-place)
	}
	if got := tt.Stats().Layers - layers; got != 0 {
		t.Errorf("the dock made %d layers as it came and went", got)
	}
	// The snack bar that says that the task is done goes by itself after a few seconds, with a move of its own, which is not the dock's: the window is at rest
	// once it has.
	tt.Advance(tmAfter + 10*time.Second)
	tmRests(t, tt, "the dock has gone, the snack bar has gone and the tail is over")
}

// The card of the dock does not change its height where its task ends well, however its buttons change; and a task that fails folds the wave of the dock away on
// a spring, and the card, which is at the bottom, comes down with it.
func TestTheCardOfTheDockKeepsItsHeightWhereTheTaskEndsAndFoldsItsWaveWhereItFails(t *testing.T) {
	task := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	f, root, tt := tmDockWindow(t, task)
	title := "Install nodejs@1.nodejs"
	tmUntil(t, root, tt, "the dock", func(nodes []*kit.Node) bool { return tmDock(nodes, title) != nil })
	tsSettle(tt)
	running := tmDock(tmNodes(root, tt), title)
	was, height := running.Rect.Y, running.Rect.H
	task.Status = remote.TaskFailed
	tmTasks(root, f, task)
	var tops []float32
	tmUntil(t, root, tt, "the failure in the dock", func(nodes []*kit.Node) bool {
		return slices.ContainsFunc(nodes, func(n *kit.Node) bool {
			return n.Role == kit.RoleButton && strings.HasPrefix(n.Name, "Install nodejs@1.nodejs failed")
		})
	})
	for range 60 {
		for _, n := range tmNodes(root, tt) {
			if n.Role == kit.RoleButton && strings.HasPrefix(n.Name, "Install nodejs@1.nodejs failed") {
				tops = append(tops, n.Rect.Y)
			}
		}
	}
	end := tops[len(tops)-1]
	if end-was < pages.WaveHeight-2 {
		t.Errorf("the card came down by %.1f dp as the wave folded, from a card %.0f dp high: the wave is %.0f dp high", end-was, height, pages.WaveHeight)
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
	f, root, tt := tmDockWindow(t)
	running := tmTask(6, "nodejs", remote.TaskRunning, 0.42)
	title := "Install nodejs@1.nodejs"
	tmTasks(root, f, running)
	tmUntil(t, root, tt, "the dock", func(nodes []*kit.Node) bool { return tmDock(nodes, title) != nil })
	tsSettle(tt)
	running.Status = remote.TaskSucceeded
	tmTasks(root, f, running)
	var snacks []float32
	together := 0
	step := func(nodes []*kit.Node) {
		var snack *kit.Node
		for _, n := range nodes {
			if n.Role == kit.RoleText && n.Text == title+": done" {
				snack = n
			}
		}
		if snack == nil {
			return
		}
		snacks = append(snacks, snack.Rect.Y)
		if dock := tmDock(nodes, title); dock != nil {
			together++
			if bottom := snack.Rect.Y + snack.Rect.H; bottom > dock.Rect.Y {
				t.Fatalf("the snack bar is down to %.1f dp, over the card of the dock, which begins at %.1f", bottom, dock.Rect.Y)
			}
		}
	}
	step(tmUntil(t, root, tt, "the snack bar", func(nodes []*kit.Node) bool {
		return slices.ContainsFunc(nodes, func(n *kit.Node) bool { return n.Role == kit.RoleText && n.Text == title+": done" })
	}))
	for range 130 {
		step(tmNodes(root, tt))
	}
	if together < 60 {
		t.Fatalf("the snack bar and the dock were shown together in %d frames", together)
	}
	most, moved := float32(0), 0
	for i := 1; i < len(snacks); i++ {
		if d := snacks[i] - snacks[i-1]; d > 0.5 {
			moved++
			most = max(most, d)
		} else if d < -0.5 && snacks[i-1]-snacks[i] > 0.5 && moved > 0 {
			t.Errorf("snack frame %d: the snack bar went up, from %.1f to %.1f dp", i, snacks[i-1], snacks[i])
		}
	}
	if moved < 6 || most > 40 {
		t.Errorf("the snack bar went down in %d frames, by %.1f dp at the most in one: it should glide with the dock", moved, most)
	}
}
