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

package pages_test

// The drawn parts of a task (the mark, the stages and the wave: docs/en/dev/design-system.md#the-tasks-and-the-dock), in a window of rows like those of the
// list of the tasks. The tests step the clock a frame at a time, and read what the parts draw from the pixels of the window, which is what a person sees:
//
//   - awake on touch: they move at their entrance and while they are touched, a task that runs holds them awake, and after the tail they draw no frame;
//   - a window that is hidden or not the one in use stops them at once, and with less motion nothing moves;
//   - a task that fails shakes its mark once, and one that succeeds rings its check with light;
//   - the wave swells with the progress, and the stages fill in turn;
//   - a frame allocates nothing of its own, and costs the software renderer what the budgets say.

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// partsFrame is the step of a display, which the tests move the clock by.
const partsFrame = 16 * time.Millisecond

// The geometry of a window of the parts, in dp: the room around the rows, the room between them, and where each part of a row is. A row is a mark
// in a box of its own, so that what goes out of it has room, a label, the stages and the wave.
const (
	partsInset  = 16
	partsGap    = 10
	partsRowH   = 48
	partsPitch  = partsRowH + partsGap
	partsMarkX  = partsInset + 12 + 32
	partsStageX = partsInset + 12 + 64 + 12 + 130 + 12
	partsWaveX  = partsStageX + pages.StagesWidth + 12
)

// partsRow is the three parts of one task, which a test changes through its signals.
type partsRow struct {
	status   *ui.Signal[pages.Status]
	stage    *ui.Signal[string]
	progress *ui.Signal[float64]
}

func newPartsRow(status pages.Status, stage string, progress float64) *partsRow {
	return &partsRow{status: ui.NewSignal(status), stage: ui.NewSignal(stage), progress: ui.NewSignal(progress)}
}

// partsOptions say how a window of the parts is made: its size (760 by what the rows need, by default), its theme, whether the desktop asks for less
// motion (reduced), or the theme does (still), and the tail of its parts (the desktop's, by default).
type partsOptions struct {
	width, height  float32
	dark           bool
	reduced, still bool
	tail           time.Duration
}

// parts is a window that draws the parts of some rows.
type parts struct {
	t    *testing.T
	tt   *ui.Tester
	env  *kit.Env
	rows []*partsRow
	tail time.Duration
}

// partsWindow draws the parts of rows, which it has drawn once.
func partsWindow(t *testing.T, o partsOptions, rows ...*partsRow) *parts {
	t.Helper()
	loadIcons(t)
	if o.width == 0 {
		o.width = 760
	}
	if o.height == 0 {
		o.height = float32(2*partsInset + len(rows)*partsPitch)
	}
	theme := kit.NewTheme(testSeed, o.dark, o.still, 1)
	env := kit.NewEnv(theme)
	env.Reg.CollectText = true
	p := &parts{t: t, env: env, rows: rows, tail: o.tail}
	p.tt = ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			cs := k.Colors()
			ui.Column().Style(s.Padding(partsInset), s.Gap(partsGap), s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.SurfaceContainerLow)).Children(func() {
				for i, row := range rows {
					p.row(k, i, row)
				}
			})
		})
	}, o.width, o.height, ui.TesterOptions{ReduceMotion: o.reduced})
	t.Cleanup(func() {
		checkReactive(t, p.tt)
		p.tt.Close()
	})
	p.tt.Frame()
	return p
}

// row is one row of the window: the touches of the row wake its three parts together.
func (p *parts) row(k kit.Ctx, i int, row *partsRow) {
	cs := k.Colors()
	touches := pages.NewTouches(k, pages.Motion{Tail: p.tail})
	el := ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 12, 8, 12), s.Radius(16), k.Background(cs.SurfaceContainerHigh))
	touches.Attach(el)
	el.Children(func() {
		ui.Box().Style(s.Width(64), s.Height(32), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			pages.TaskMark(k, func() pages.MarkSpec {
				return pages.MarkSpec{Status: row.status.Get(), Stage: row.stage.Get(), Progress: row.progress.Get()}
			}, 32, touches)
		})
		ui.Column().Style(s.Width(130)).Children(func() {
			kit.Label(k, fmt.Sprint("task ", i), kit.Type(kit.BodyMedium), cs.OnSurface)
		})
		pages.TaskStages(k, func() pages.StagesSpec {
			return pages.StagesSpec{Stage: row.stage.Get(), Progress: row.progress.Get(), Status: row.status.Get()}
		}, touches)
		pages.TaskWave(k, func() pages.WaveSpec {
			return pages.WaveSpec{ID: fmt.Sprint("wave", i), Label: fmt.Sprint("task ", i), Status: row.status.Get(), Progress: row.progress.Get()}
		}, touches).Style(s.Grow(1))
	})
}

// rowTop is where the row i starts, in dp from the top of the window.
func rowTop(i int) float32 { return float32(partsInset + i*partsPitch) }

// markBox is where the mark of the row i is, with the room that what goes out of it has.
func markBox(i int) image.Rectangle {
	top := int(rowTop(i)) + partsRowH/2
	return image.Rect(partsMarkX-34, top-30, partsMarkX+34, top+30)
}

// stagesBox is where the stages of the row i are, and its cell the cell of stage n.
func stagesBox(i int) image.Rectangle {
	top := int(rowTop(i)) + partsRowH/2
	return image.Rect(partsStageX, top-9, partsStageX+pages.StagesWidth, top+9)
}

func stageCell(i, n int) image.Rectangle {
	box := stagesBox(i)
	left := box.Min.X + n*(pages.StageSize+pages.StageGap)
	return image.Rect(left, box.Min.Y, left+pages.StageSize, box.Max.Y)
}

// waveBox is where the wave of the row i is, in a window of the width of the default.
func waveBox(i, width int) image.Rectangle {
	top := int(rowTop(i)) + partsRowH/2
	return image.Rect(partsWaveX, top-pages.WaveHeight/2, width-partsInset-12, top+pages.WaveHeight/2)
}

// step steps the clock a frame at a time, 16 ms each, for d.
func (p *parts) step(d time.Duration) {
	p.t.Helper()
	for elapsed := time.Duration(0); elapsed < d; elapsed += partsFrame {
		p.tt.Frame()
	}
}

// frames is how many frames of the window did work so far.
func (p *parts) frames() int { return p.tt.Stats().Frames }

// drawnIn is how many frames did work while step ran for d.
func (p *parts) drawnIn(d time.Duration) int {
	p.t.Helper()
	before := p.frames()
	p.step(d)
	return p.frames() - before
}

// rests holds the window at rest: in the next two seconds it draws no frame, asks for none, and has nothing that animates.
func (p *parts) rests(what string) {
	p.t.Helper()
	if got := p.drawnIn(2 * time.Second); got != 0 || p.tt.FrameRequested() || p.tt.Animating() {
		p.t.Errorf("%s: %d frames were drawn in two seconds, the window asks for a frame: %v, animates: %v", what, got, p.tt.FrameRequested(), p.tt.Animating())
	}
}

// partsAfter is how long after its entrance or its last touch a part is awake: the burst of its entrance, the moment of full energy that a touch has, and its tail,
// and a second more.
func partsAfter(tail time.Duration) time.Duration {
	return kit.EntranceBurst + kit.AwakeGrace + tail + time.Second
}

// colour is a colour of the scheme in the theme of the window.
func (p *parts) colour(c kit.Color) s.Color { return c.In(p.env.Theme()) }

// copyOf is a picture of the window that later frames leave as it is.
func (p *parts) copyOf() *image.RGBA {
	img := p.tt.Image()
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}

func pixChannel(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// pixNear counts the pixels of img inside r that are within tol of c in each channel.
func pixNear(img *image.RGBA, r image.Rectangle, c s.Color, tol int) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			o := img.PixOffset(x, y)
			if pixChannel(img.Pix[o], c.R) <= tol && pixChannel(img.Pix[o+1], c.G) <= tol && pixChannel(img.Pix[o+2], c.B) <= tol {
				n++
			}
		}
	}
	return n
}

// pixDiffer counts the pixels of r that differ between a and b by more than tol in some channel.
func pixDiffer(a, b *image.RGBA, r image.Rectangle, tol int) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			o := a.PixOffset(x, y)
			if pixChannel(a.Pix[o], b.Pix[o]) > tol || pixChannel(a.Pix[o+1], b.Pix[o+1]) > tol || pixChannel(a.Pix[o+2], b.Pix[o+2]) > tol {
				n++
			}
		}
	}
	return n
}

// The window of the tests is laid out as the geometry above says: the wave is where the registry has it.
func TestThePartsOfATaskAreWhereTheTestsLookForThem(t *testing.T) {
	p := partsWindow(t, partsOptions{}, newPartsRow(pages.Running, "download", 0.42), newPartsRow(pages.Queued, "", -1))
	for i := range p.rows {
		found := false
		for _, n := range p.env.Reg.Snapshot(p.tt.Frame) {
			if n.Role == kit.RoleText && n.Rect.X > partsStageX && n.Rect.Y > rowTop(i) && n.Rect.Y < rowTop(i)+partsRowH {
				found = true
				want := waveBox(i, 760)
				if int(n.Rect.X) != want.Min.X || int(n.Rect.W) != want.Dx() || int(n.Rect.Y) != want.Min.Y || int(n.Rect.H) != want.Dy() {
					t.Errorf("the wave of row %d is at %v, the tests look for it at %v", i, n.Rect, want)
				}
			}
		}
		if !found {
			t.Errorf("the registry has no wave in row %d", i)
		}
	}
}

// A task that waits, one that succeeded and one that failed move as they are shown and for the tail of a touch, and then draw no frame, ask for none and have
// nothing that animates, with the tail of the desktop and with that of a finger.
func TestThePartsOfATaskThatDoesNotRunMoveAtTheirEntranceAndRestAfterTheTail(t *testing.T) {
	for name, tail := range map[string]time.Duration{"desktop": kit.DesktopTail, "phone": kit.PhoneTail} {
		t.Run(name, func(t *testing.T) {
			p := partsWindow(t, partsOptions{tail: tail}, newPartsRow(pages.Queued, "", -1), newPartsRow(pages.Succeeded, "done", 1), newPartsRow(pages.Failed, "verify", 1))
			if got := p.drawnIn(time.Second); got < 10 || got > 64 {
				t.Errorf("%d frames were drawn in the first second, as the parts come: want 10 to 64, at most one in each frame of the display", got)
			}
			p.step(partsAfter(tail))
			p.rests("the entrance and the tail are over")
		})
	}
}

// The pointer that is over a row, or moves over it, wakes its parts: they move for as long as the pointer is there, and rest the tail after it left.
func TestAPointerOverARowWakesItsPartsAndTheyRestAfterTheTail(t *testing.T) {
	p := partsWindow(t, partsOptions{}, newPartsRow(pages.Succeeded, "done", 1), newPartsRow(pages.Queued, "", -1))
	p.step(partsAfter(kit.DesktopTail))
	p.rests("before the pointer comes")

	over := ui.Point{X: partsMarkX, Y: rowTop(1) + partsRowH/2}
	p.tt.MoveTo(over)
	if got := p.drawnIn(time.Second); got < 10 {
		t.Errorf("the pointer is over the row and %d frames were drawn in a second: the parts are not awake", got)
	}
	p.step(5 * time.Second)
	if got := p.drawnIn(time.Second); got < 10 {
		t.Errorf("the pointer is still over the row, and only %d frames were drawn in a second: the pointer holds the parts awake", got)
	}
	p.tt.MoveTo(ui.Point{X: 740, Y: 4})
	p.step(partsAfter(kit.DesktopTail))
	p.rests("the pointer left and the tail is over")
}

// The wave, the stages and the mark of a task that runs are held awake by it, however long: they never come to rest while it runs, and rest once it has
// succeeded and the rings of light have gone out.
func TestATaskThatRunsHoldsItsPartsAwakeUntilItEnds(t *testing.T) {
	row := newPartsRow(pages.Running, "download", 0.42)
	p := partsWindow(t, partsOptions{}, row)
	p.step(30 * time.Second)
	if got := p.drawnIn(time.Second); got < 20 || got > 64 {
		t.Errorf("a task that runs has %d frames in a second after thirty seconds: it should hold the parts awake", got)
	}
	row.status.Set(pages.Succeeded)
	row.stage.Set("done")
	row.progress.Set(1)
	p.step(partsAfter(kit.DesktopTail) + time.Duration(pages.RingSpan*float64(time.Second)))
	p.rests("the task succeeded and its tail is over")
}

// A window that is hidden, or that the system does not draw as active, stops what moves at once; the parts go on from where they were when it is back.
func TestAHiddenOrInactiveWindowStopsThePartsAtOnce(t *testing.T) {
	for name, away := range map[string]struct{ leave, back func(*ui.Tester) }{
		"not active": {func(tt *ui.Tester) { tt.SetWindowActive(false) }, func(tt *ui.Tester) { tt.SetWindowActive(true) }},
		"hidden":     {func(tt *ui.Tester) { tt.SetWindowHidden(true) }, func(tt *ui.Tester) { tt.SetWindowHidden(false) }},
	} {
		t.Run(name, func(t *testing.T) {
			p := partsWindow(t, partsOptions{}, newPartsRow(pages.Running, "download", 0.42))
			p.step(2 * time.Second)
			away.leave(p.tt)
			p.step(time.Second)
			p.rests("the window is away")
			away.back(p.tt)
			if got := p.drawnIn(time.Second); got < 10 {
				t.Errorf("%d frames were drawn in the second after the window was back: the task runs, and its parts go on", got)
			}
		})
	}
}

// With less motion, whether the desktop asks for it or the theme does, nothing moves: the parts of a task that runs are the same picture whenever
// they are drawn, no frame is asked for, and a task that fails or succeeds shows it at once, with no shake, no ring of light and no check that draws itself.
func TestWithLessMotionThePartsStandStill(t *testing.T) {
	for name, o := range map[string]partsOptions{"the desktop asks": {reduced: true}, "the theme asks": {still: true}} {
		t.Run(name, func(t *testing.T) {
			running, failing, succeeding := newPartsRow(pages.Running, "download", 0.42), newPartsRow(pages.Running, "unpack", 1), newPartsRow(pages.Running, "unpack", 1)
			p := partsWindow(t, o, running, failing, succeeding)
			p.step(time.Second)
			first := p.copyOf()
			if got := p.drawnIn(3 * time.Second); got != 0 || p.tt.FrameRequested() {
				t.Errorf("%d frames were drawn in three seconds of a task that runs, and the window asks for a frame: %v", got, p.tt.FrameRequested())
			}
			if n := pixDiffer(first, p.copyOf(), image.Rect(0, 0, 760, p.tt.Image().Bounds().Dy()), 2); n != 0 {
				t.Errorf("%d pixels of the parts of a task that runs changed in three seconds", n)
			}
			failing.status.Set(pages.Failed)
			succeeding.status.Set(pages.Succeeded)
			succeeding.stage.Set("done")
			succeeding.progress.Set(1)
			p.step(2 * partsFrame)
			settled := p.copyOf()
			for _, ms := range []int{16, 100, 250, 700} {
				p.step(time.Duration(ms) * time.Millisecond)
				for i := 1; i <= 2; i++ {
					if n := pixDiffer(settled, p.copyOf(), markBox(i), 2); n != 0 {
						t.Errorf("%d ms after the task of row %d ended, %d pixels of its mark changed: with less motion it is what it ends as, at once", ms, i, n)
					}
				}
			}
			p.rests("the tasks have ended")
		})
	}
}

// pixMass is where, in x, the pixels of r that differ from the background c by more than tol are on average, and how many there are: where the mark is, whatever
// it is made of at the moment (its disc, its light, its shadow).
func pixMass(img *image.RGBA, r image.Rectangle, c s.Color, tol int) (x float64, n int) {
	for py := r.Min.Y; py < r.Max.Y; py++ {
		for px := r.Min.X; px < r.Max.X; px++ {
			o := img.PixOffset(px, py)
			if pixChannel(img.Pix[o], c.R) > tol || pixChannel(img.Pix[o+1], c.G) > tol || pixChannel(img.Pix[o+2], c.B) > tol {
				x, n = x+float64(px), n+1
			}
		}
	}
	if n > 0 {
		x /= float64(n)
	}
	return x, n
}

// The mark of a task that fails shakes: it is pulled to one side and the other, a swing at a time, each smaller than the one before, and it is in its place again;
// before the task fails, and after the shake, it stands still.
func TestTheMarkOfATaskThatFailsShakesOnceAndRests(t *testing.T) {
	// It starts from the disc of a task that succeeded, which is as wide on one side as on the other: the ring of a task that runs is a stretch of a circle, whose
	// middle is not that of the mark, and the disc of one that waits is hardly to be told from its row.
	row := newPartsRow(pages.Succeeded, "done", 1)
	p := partsWindow(t, partsOptions{}, row)
	p.step(4 * time.Second)
	inRow := image.Rect(partsMarkX-34, int(rowTop(0))+2, partsMarkX+34, int(rowTop(0))+partsRowH-2)
	background := p.colour(partsScheme.SurfaceContainerHigh)
	where := func() float64 {
		x, n := pixMass(p.tt.Image(), inRow, background, 10)
		if n < 100 {
			t.Fatalf("only %d pixels of the mark are seen", n)
		}
		return x
	}
	before := where()
	for range 20 {
		p.tt.Frame()
		if x := where(); math.Abs(x-before) > 0.3 {
			t.Fatalf("the mark of a task that succeeded is pulled to %.2f from %.2f: it is not shaken before the task fails", x, before)
		}
	}
	row.status.Set(pages.Failed)
	var xs []float64
	for range 75 {
		p.tt.Frame()
		xs = append(xs, where())
	}
	end := xs[len(xs)-1]
	t.Logf("xs %.2f", xs[:30])
	var offsets []float64
	for _, x := range xs {
		offsets = append(offsets, x-end)
	}
	most, least := slices.Max(offsets), slices.Min(offsets)
	if most < 2 || least > -2 {
		t.Errorf("the mark swung from %.1f to %.1f dp: it should be pulled to both sides by more than 2 dp", least, most)
	}
	if reach := math.Max(most, -least); reach > pages.ShakeReachOf+0.6 {
		t.Errorf("the mark was pulled %.1f dp, over the %v dp of its reach", reach, pages.ShakeReachOf)
	}
	// Each swing is smaller than the one before it: the largest of the first quarter second is over the largest of the second.
	half := len(offsets) / 4
	first, second := 0.0, 0.0
	for i, o := range offsets {
		switch {
		case i < half:
			first = math.Max(first, math.Abs(o))
		case i < 2*half:
			second = math.Max(second, math.Abs(o))
		}
	}
	if second >= first {
		t.Errorf("the swings do not die out: %.2f dp in the first 300 ms, %.2f dp in the next 300 ms", first, second)
	}
	for i, o := range offsets[len(offsets)-15:] {
		if math.Abs(o) > 0.3 {
			t.Errorf("%d frames before the end of a second the mark is %.2f dp from its place: it should stand still", 15-i, o)
		}
	}
}

// The mark of a task that succeeded rings its check with light: a glow and two rings go out of it, and the check draws itself after the disc has come, and
// when the light is gone the mark is the disc with its check, which is what a task that succeeded long ago shows at once.
func TestTheMarkOfATaskThatSucceededRingsItsCheckWithLight(t *testing.T) {
	row := newPartsRow(pages.Running, "unpack", 1)
	p := partsWindow(t, partsOptions{}, row)
	p.step(2 * time.Second)
	row.status.Set(pages.Succeeded)
	row.stage.Set("done")
	// The frames, by the number of frames since the task succeeded: 32, 64, 192, 256, 496 and 1000 ms.
	frames := map[int]*image.RGBA{}
	asked := []int{2, 4, 12, 16, 31, 62}
	for n, i := 0, 0; n < 63; n++ {
		p.tt.Frame()
		if i < len(asked) && n+1 == asked[i] {
			frames[n+1] = p.copyOf()
			i++
		}
	}
	p.step(partsAfter(kit.DesktopTail))
	final := p.copyOf()
	// The light is what the pictures show outside the disc and its overshoot, which the final picture does not.
	outside := markBox(0)
	centre := int(rowTop(0)) + partsRowH/2
	hole := image.Rect(partsMarkX-20, centre-20, partsMarkX+20, centre+20)
	lit := func(img *image.RGBA) int { return pixDiffer(img, final, outside, 6) - pixDiffer(img, final, hole, 6) }
	for _, c := range []struct{ frame, ms int }{{12, 192}, {16, 256}} {
		if n := lit(frames[c.frame]); n < 150 {
			t.Errorf("%d ms after the task succeeded %d pixels around the disc are lit: the rings of light are not there", c.ms, n)
		}
	}
	if n := lit(frames[62]); n > 20 {
		t.Errorf("a second after the task succeeded %d pixels around the disc are still lit: the light should be gone", n)
	}
	// The check draws itself after the disc has come: none of it before CheckDelay, and all of it once the spring has settled.
	check := p.colour(partsScheme.OnPrimary)
	inDisc := image.Rect(partsMarkX-12, centre-12, partsMarkX+12, centre+12)
	early, drawn, done := pixNear(frames[2], inDisc, check, 14), pixNear(frames[16], inDisc, check, 14), pixNear(final, inDisc, check, 14)
	if early > 0 {
		t.Errorf("%d pixels of the check were drawn 32 ms after the task succeeded, before it draws itself", early)
	}
	if done < 20 || drawn < done/2 {
		t.Errorf("the check has %d pixels at 256 ms and %d once drawn: it should be well on its way at 256 ms, and 20 pixels or more at the end", drawn, done)
	}
	if got := pixNear(final, inDisc, p.colour(partsScheme.Primary), 6); got < 200 {
		t.Errorf("the disc of a task that succeeded has %d pixels of the primary colour, want 200 or more", got)
	}
}

// The wave swells with the progress of the task, flat where the work begins, at its highest half way and flat again as it ends: a stretch of it, at the
// same place on the line, is higher at half than at nine tenths.
func TestTheWaveOfATaskSwellsWithItsProgress(t *testing.T) {
	half, nearEnd := newPartsRow(pages.Running, "download", 0.5), newPartsRow(pages.Running, "download", 0.9)
	p := partsWindow(t, partsOptions{}, half, nearEnd)
	line := p.colour(partsScheme.Primary)
	// How high the line goes above and below the middle of the wave, along its first stretch, which both have before their beads, over a few frames.
	reach := func(i int) int {
		box := waveBox(i, 760)
		stretch := image.Rect(box.Min.X+4, box.Min.Y, box.Min.X+4+int(pages.WaveLength*2), box.Max.Y)
		highest := 0
		for range 24 {
			p.tt.Frame()
			img := p.tt.Image()
			top, bottom := box.Max.Y, box.Min.Y
			for y := stretch.Min.Y; y < stretch.Max.Y; y++ {
				if pixNear(img, image.Rect(stretch.Min.X, y, stretch.Max.X, y+1), line, 12) > 0 {
					top, bottom = min(top, y), max(bottom, y)
				}
			}
			highest = max(highest, bottom-top+1)
		}
		return highest
	}
	a, b := reach(0), reach(1)
	if a < b+3 {
		t.Errorf("the wave at one half is %d dp high and at nine tenths %d dp: it should swell half way and lie down again toward the end", a, b)
	}
}

// The stages fill in turn: with the installation at the verification, the first two shapes are full, the third is half of one, and the last is a ghost that is not
// of the colour of what is done; a row that ends well fills them all, one after the other.
func TestTheStagesFillInTurn(t *testing.T) {
	row := newPartsRow(pages.Running, "verify", 1)
	p := partsWindow(t, partsOptions{}, row)
	p.step(2 * time.Second)
	done := p.colour(partsScheme.Primary)
	count := func(img *image.RGBA, n int) int { return pixNear(img, stageCell(0, n), done, 24) }
	img := p.copyOf()
	full0, full1, half, ghost := count(img, 0), count(img, 1), count(img, 2), count(img, 3)
	if full0 < 60 || full1 < 40 {
		t.Errorf("the first two stages have %d and %d pixels of the colour of what is done, want 60 and 40 or more", full0, full1)
	}
	if half < full0/6 || half > full0*3/4 {
		t.Errorf("the third stage has %d pixels of that colour, where the first has %d: it should be about half filled", half, full0)
	}
	if ghost > 6 {
		t.Errorf("the last stage has %d pixels of that colour while the installation has not come to it", ghost)
	}

	row.status.Set(pages.Succeeded)
	row.stage.Set("done")
	p.step(2 * partsFrame)
	soon := p.copyOf()
	if first, last := count(soon, 0), count(soon, 3); first <= last+8 {
		t.Errorf("30 ms after the task succeeded the first shape has %d pixels and the last %d: they fill in turn, the first one first", first, last)
	}
	p.step(time.Second)
	end := p.copyOf()
	for n := range pages.StageCount {
		if got := count(end, n); got < 40 {
			t.Errorf("a second after the task succeeded stage %d has %d pixels of the colour of what is done: it is not full", n, got)
		}
	}
}

// allocatedBy counts the objects that the functions of the package of this test's subject allocated themselves while run ran, by the function that allocated:
// the toolkit that a part calls to draw (a path, a gradient) allocates for itself, which is its own, and what a part allocates is what the part does.
func allocatedBy(prefix string, run func()) (own int, sites map[string]int) {
	was := runtime.MemProfileRate
	runtime.MemProfileRate = 1
	defer func() { runtime.MemProfileRate = was }()
	read := func() map[[32]uintptr]int64 {
		runtime.GC()
		records := make([]runtime.MemProfileRecord, 4096)
		n, ok := runtime.MemProfile(records, true)
		for !ok {
			records = make([]runtime.MemProfileRecord, n+512)
			n, ok = runtime.MemProfile(records, true)
		}
		counts := map[[32]uintptr]int64{}
		for _, r := range records[:n] {
			counts[r.Stack0] += r.AllocObjects
		}
		return counts
	}
	before := read()
	run()
	after := read()
	sites = map[string]int{}
	for stack, count := range after {
		delta := count - before[stack]
		if delta <= 0 {
			continue
		}
		pcs := stack[:]
		for len(pcs) > 0 && pcs[len(pcs)-1] == 0 {
			pcs = pcs[:len(pcs)-1]
		}
		frames := runtime.CallersFrames(pcs)
		for {
			frame, more := frames.Next()
			if !strings.HasPrefix(frame.Function, "runtime.") {
				if strings.HasPrefix(frame.Function, prefix) {
					own += int(delta)
					sites[fmt.Sprintf("%s:%d", frame.Function, frame.Line)] += int(delta)
				}
				break
			}
			if !more {
				break
			}
		}
	}
	return own, sites
}

// The parts of a task allocate nothing of their own in a frame: the paths, the stops of the gradients and the numbers that a frame needs are made once and
// kept, so that the objects that a frame allocates are those that the toolkit allocates to paint what it is told to (a path that is drawn, a gradient), and not one
// is allocated by the code of the parts.
func TestThePartsOfATaskAllocateNothingOfTheirOwnInAFrame(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates for itself")
	}
	var rows []*partsRow
	for i := range 6 {
		rows = append(rows, newPartsRow(pages.Running, "download", 0.1+0.15*float64(i)))
	}
	rows = append(rows, newPartsRow(pages.Running, "unpack", -1))
	p := partsWindow(t, partsOptions{width: 1280, height: 800}, rows...)
	p.step(3 * time.Second)
	before := p.frames()
	own, sites := allocatedBy("github.com/version-fox/vfox-plus/mygo/ui/pages.", func() {
		p.step(2 * time.Second)
	})
	// The awake regions ask for thirty frames a second, which a display of the tester's sixty hertz gives every third step at the least.
	if drawn := p.frames() - before; drawn < 30 {
		t.Fatalf("the parts of the rows are not awake: %d frames were drawn in 125 steps", drawn)
	}
	if own > 0 {
		t.Errorf("the parts allocated %d objects of their own in %d frames: %v", own, p.frames()-before, sites)
	}
}

// The frames in which the parts of a task move cost the software renderer what the budgets say (as those of the surfaces do,
// docs/en/dev/design-system.md#motion): the median of a frame of eight running tasks, in a window of 1280 by 800 dp, and its 95th percentile, and not more than
// two and a half times what the parts that they replace cost (a spinner and a wavy bar for a task that runs). The two times are those of the machine that the
// budgets were set on, and stretch where the machine that draws is slower (frametime.Machine.Budget, up to three times), as the half of the median does that
// the ratio is held from: the machine that they are stretched for is the best of the machines that the attempts measured, as the frames are.
func TestTheFramesOfThePartsAreWithinTheBudgets(t *testing.T) {
	frametime.Skip(t)
	const median, p95, frames, attempts = 8 * time.Millisecond, 16 * time.Millisecond, 90, 3
	var machine frametime.Machine
	measure := func(build func() *ui.Tester) (time.Duration, time.Duration) {
		var best, tail time.Duration
		for attempt := range attempts {
			// The machine is measured in each attempt, as the processor may have been busy at one moment and not at the next.
			if now := frameMachine(t); machine == (frametime.Machine{}) {
				machine = now
			} else {
				machine = machine.Fastest(now)
			}
			tt := build()
			var times []time.Duration
			for range frames {
				start := time.Now()
				tt.Advance(0)
				tt.Image()
				times = append(times, time.Since(start))
			}
			sorted := slices.Sorted(slices.Values(times))
			got := sorted[len(sorted)/2]
			if attempt == 0 || got < best {
				best, tail = got, sorted[min(len(sorted)*95/100, len(sorted)-1)]
			}
		}
		return best, tail
	}
	newMedian, newTail := measure(func() *ui.Tester {
		var rows []*partsRow
		for i := range 8 {
			rows = append(rows, newPartsRow(pages.Running, "download", 0.08+0.11*float64(i)))
		}
		p := partsWindow(t, partsOptions{width: 1280, height: 800}, rows...)
		p.step(2 * time.Second)
		return p.tt
	})
	oldMedian, oldTail := measure(func() *ui.Tester {
		loadIcons(t)
		env := kit.NewEnv(kit.NewTheme(testSeed, false, false, 1))
		tt := ui.NewTester(func() {
			env.Window(func() {
				k := kit.Ctx{Env: env}
				cs := k.Colors()
				ui.Column().Style(s.Padding(partsInset), s.Gap(partsGap), s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.SurfaceContainerLow)).Children(func() {
					for i := range 8 {
						ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Padding(8, 12, 8, 12), s.Radius(16), k.Background(cs.SurfaceContainerHigh)).Children(func() {
							kit.LoadingIndicator(k, func() kit.LoadingSpec { return kit.LoadingSpec{ID: fmt.Sprint("spin", i), Size: 32, Label: "running"} })
							kit.WavyProgress(k, func() kit.WavySpec {
								return kit.WavySpec{ID: fmt.Sprint("bar", i), Value: 0.08 + 0.11*float64(i), Label: "running"}
							}).Style(s.Width(480))
						})
					}
				})
			})
		}, 1280, 800)
		t.Cleanup(tt.Close)
		tt.Frame()
		tt.Advance(2 * time.Second)
		return tt
	})
	medianBudget, p95Budget := machine.Budget(median), machine.Budget(p95)
	t.Logf("a frame of eight running tasks: %.2f ms at the median and %.2f ms at the 95th percentile; the spinner and the bar that they replace: %.2f ms and %.2f ms (%v, so that the budgets are %v and %v)",
		float64(newMedian)/1e6, float64(newTail)/1e6, float64(oldMedian)/1e6, float64(oldTail)/1e6, machine, medianBudget, p95Budget)
	if newMedian > medianBudget {
		t.Errorf("a frame costs %v at the median, over the %v of the budget", newMedian, medianBudget)
	}
	if newTail > p95Budget {
		t.Errorf("a frame costs %v at the 95th percentile, over the %v of the budget", newTail, p95Budget)
	}
	if oldMedian > 0 && newMedian > oldMedian*5/2 && newMedian > medianBudget/2 {
		t.Errorf("a frame costs %v where what it replaces cost %v: over two and a half times, and over half of the budget", newMedian, oldMedian)
	}
}

// partsScheme is the scheme of the colours, which a test reads outside of a window.
var partsScheme = kit.Ctx{}.Colors()
