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

// What a row of the list of the tasks does as its task comes, fails and ends (docs/en/dev/design-system.md#the-tasks-and-the-dock): it rises into its
// place and fades in, it shakes once as its task fails, and what shows how far the task has come stays a moment after the task ended. The tests step the clock a frame
// at a time and read the pixels of a window, where a row is a block of one colour.

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// liveRow is one row of a window of the rows that Live moves: the block, and whether its task has failed.
type liveRow struct {
	id     int
	failed *ui.Signal[bool]
}

// liveRows is a window of blocks, one for each row, which come after the first frame as the rows of a list that grows do.
type liveRows struct {
	t     *testing.T
	tt    *ui.Tester
	env   *kit.Env
	ids   *ui.Signal[[]int]
	rows  map[int]*liveRow
	ready bool
}

const (
	liveWidth = 240
	liveHigh  = 40
	liveGap   = 10
	liveInset = 16
)

// newLiveRows makes a window of the rows of ids, which are there as the window is first drawn: they do not arrive, as the rows of a page that is shown do not.
// still makes the theme ask for less motion.
func newLiveRows(t *testing.T, still bool, ids ...int) *liveRows {
	t.Helper()
	loadIcons(t)
	env := kit.NewEnv(kit.NewTheme(testSeed, false, still, 1))
	l := &liveRows{t: t, env: env, ids: ui.NewSignalFunc(ids, nil), rows: map[int]*liveRow{}}
	for _, id := range ids {
		l.rows[id] = &liveRow{id: id, failed: ui.NewSignal(false)}
	}
	l.tt = ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			cs := k.Colors()
			ui.Column().Style(s.Padding(liveInset), s.Gap(liveGap), s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.SurfaceContainerLow)).Children(func() {
				ui.For(l.ids.Get, func(id int) int { return id }, func(id int) {
					row := l.rows[id]
					el := ui.Box().Style(s.Width(liveWidth), s.Height(liveHigh), s.Radius(12), k.Background(cs.Primary))
					pages.Live(k, el, l.ready, row.failed.Get)
					el.Children(func() {})
				})
			})
		})
	}, 320, 260, ui.TesterOptions{})
	t.Cleanup(func() {
		checkReactive(t, l.tt)
		l.tt.Close()
	})
	l.tt.Frame()
	l.ready = true
	return l
}

// add brings the row id to the list, as a task that was queued after the list was shown.
func (l *liveRows) add(id int) {
	l.rows[id] = &liveRow{id: id, failed: ui.NewSignal(false)}
	l.ids.Set(append(append([]int(nil), ui.Untrack(l.ids.Get)...), id))
}

// where is how the block of the row i lies in the last frame: the vertical and the horizontal centre of what differs from the background from a little above the row to
// the bottom of the window, and how much of it there is. It is asked of the last row of the window, whose room below is free for it to rise from.
func (l *liveRows) where(i int) (cx, cy, mass float64) {
	img := l.tt.Image()
	top := liveInset + i*(liveHigh+liveGap)
	r := image.Rect(0, top-liveGap/2, 320, img.Bounds().Max.Y).Intersect(img.Bounds())
	base := img.RGBAAt(4, 4)
	var sx, sy, total float64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			w := float64(pixChannel(c.R, base.R) + pixChannel(c.G, base.G) + pixChannel(c.B, base.B))
			sx += w * float64(x)
			sy += w * float64(y)
			total += w
		}
	}
	if total == 0 {
		return 0, 0, 0
	}
	// A pixel is lit between its index and the next.
	return sx/total + 0.5, sy/total + 0.5, total
}

func (l *liveRows) step(n int) {
	l.t.Helper()
	for range n {
		l.tt.Frame()
	}
}

// A row that comes after the list was shown rises into its place and fades in: it begins below its place and clear, comes up and lands, and does it on springs, so that
// what it covers grows to the whole of it, and not at a rate that does not change.
func TestARowThatComesAfterTheListWasShownRisesIntoItsPlaceAndFadesIn(t *testing.T) {
	l := newLiveRows(t, false, 1)
	l.step(60)
	_, _, restMass := l.where(0)
	l.add(2)
	l.tt.Frame()
	l.step(1)
	_, y0, m0 := l.where(1)
	t.Logf("as it begins the row is %.1f dp below its place and shows %.0f%% of itself", y0-float64(liveInset+liveHigh+liveGap+liveHigh/2), 100*m0/restMass)
	if want := float64(liveInset + liveHigh + liveGap + liveHigh/2); m0 > 0 && math.Abs((y0-want)-pages.RowRise*0.8) > 5 {
		t.Errorf("the row that comes is at %.1f dp where it will be %.1f: it should begin about %d dp below its place", y0, want, pages.RowRise)
	}
	if m0 > 0.5*restMass {
		t.Errorf("the row that comes shows %.0f%% of what it will show as it begins: it should be clear", 100*m0/restMass)
	}
	var ys, ms []float64
	for range 50 {
		l.tt.Frame()
		_, y, m := l.where(1)
		ys, ms = append(ys, y), append(ms, m)
	}
	place := float64(liveInset+liveHigh+liveGap) + liveHigh/2.0
	if got := ys[len(ys)-1]; math.Abs(got-place) > 0.3 {
		t.Errorf("the row that came is %.2f dp from its place after 800 ms", got-place)
	}
	if got := ms[len(ms)-1]; math.Abs(got-restMass) > 0.02*restMass {
		t.Errorf("the row that came shows %.0f of what a row shows (%.0f) after 800 ms", got, restMass)
	}
	// It rises: where it is at the beginning is below where it is later.
	if !(ys[2] > ys[10] && ys[10] > place-1) {
		t.Errorf("the row does not come up to its place: it is at %.1f, %.1f and then %.1f dp from the top (its place %.1f)", ys[2], ys[10], ys[len(ys)-1], place)
	}
	// It fades in on a spring, and not at a steady rate: the share that is shown after the first quarter of the time it takes is more than a quarter of the whole.
	if ms[9] < 0.25*restMass {
		t.Errorf("the row shows %.0f%% of itself after 160 ms: a spring should have brought it further", 100*ms[9]/restMass)
	}
	// And it comes to rest: no frame after it.
	before := l.tt.Stats().Frames
	l.step(120)
	if got := l.tt.Stats().Frames - before; got != 0 || l.tt.Animating() || l.tt.FrameRequested() {
		t.Errorf("the row that came draws %d frames in two seconds after it is in its place; it asks for a frame: %v, animates: %v", got, l.tt.FrameRequested(), l.tt.Animating())
	}
}

// The rows that the page was shown with do not rise: they are in their place as the first frame is drawn, and nothing moves.
func TestTheRowsThatTheListWasShownWithAreInTheirPlace(t *testing.T) {
	l := newLiveRows(t, false, 1, 2)
	_, y, m := l.where(1)
	l.step(60)
	_, y2, m2 := l.where(1)
	if math.Abs(y-y2) > 0.01 || math.Abs(m-m2) > 0.001*m {
		t.Errorf("a row that the list was shown with moved from %.2f dp to %.2f dp, from a mass of %.0f to %.0f", y, y2, m, m2)
	}
}

// With less motion a row that comes is in its place at once, and no frame follows it.
func TestWithLessMotionARowThatComesIsInItsPlaceAtOnce(t *testing.T) {
	l := newLiveRows(t, true, 1)
	l.step(10)
	_, _, restMass := l.where(0)
	l.add(2)
	l.tt.Frame()
	_, y, m := l.where(1)
	place := float64(liveInset+liveHigh+liveGap) + liveHigh/2.0
	if math.Abs(y-place) > 0.01 || math.Abs(m-restMass) > 0.01*restMass {
		t.Errorf("with less motion the row that came is at %.2f dp (its place: %.2f) with %.0f of %.0f", y, place, m, restMass)
	}
	before := l.tt.Stats().Frames
	l.step(60)
	if got := l.tt.Stats().Frames - before; got != 0 {
		t.Errorf("with less motion the row that came draws %d more frames", got)
	}
}

// The row of a task that fails shakes once: it is pulled to the one side and to the other, each time less, and comes to rest where it was, and no frame follows it.
// The row of a task that was made failed does not shake.
func TestTheRowOfATaskThatFailsShakesOnceAndRests(t *testing.T) {
	l := newLiveRows(t, false, 1)
	l.step(30)
	base, _, _ := l.where(0)
	for range 20 {
		l.tt.Frame()
		if x, _, _ := l.where(0); math.Abs(x-base) > 0.05 {
			t.Fatalf("the row is pulled to %.2f from %.2f before its task failed", x, base)
		}
	}
	l.rows[1].failed.Set(true)
	var xs []float64
	for range 60 {
		l.tt.Frame()
		x, _, _ := l.where(0)
		xs = append(xs, x-base)
	}
	least, most := slices.Min(xs), slices.Max(xs)
	if most < 1 || least > -1 {
		t.Errorf("the row swung from %.2f to %.2f dp: it should be pulled to both sides by one dp or more", least, most)
	}
	if most > 2*pages.RowShake || least < -2*pages.RowShake {
		t.Errorf("the row swung from %.2f to %.2f dp: no kick is more than %d dp", least, most, pages.RowShake)
	}
	// The swings die out: the last 300 ms hold none of the size of the first 300 ms.
	first, last := 0.0, 0.0
	for i, x := range xs {
		if i < 19 {
			first = math.Max(first, math.Abs(x))
		}
		if i >= len(xs)-19 {
			last = math.Max(last, math.Abs(x))
		}
	}
	if last > 0.1*first || last > 0.1 {
		t.Errorf("the swings do not die out: %.2f dp in the first 300 ms, %.2f dp in the last 300 ms", first, last)
	}
	before := l.tt.Stats().Frames
	l.step(120)
	if got := l.tt.Stats().Frames - before; got != 0 || l.tt.Animating() || l.tt.FrameRequested() {
		t.Errorf("the row draws %d frames in two seconds after it shook once; it asks for a frame: %v, animates: %v", got, l.tt.FrameRequested(), l.tt.Animating())
	}
	// It shakes once, and not again as the failure is said again or the task is retried and fails: a failure that is already there does not shake it.
	l.rows[1].failed.Set(true)
	l.step(10)
	if got := l.tt.Stats().Frames - before; got != 0 {
		t.Errorf("the row shook again when what it knew did not change: %d frames", got)
	}
}

// With less motion the row of a task that fails does not shake.
func TestWithLessMotionTheRowOfATaskThatFailsStandsStill(t *testing.T) {
	l := newLiveRows(t, true, 1)
	l.step(10)
	base, _, _ := l.where(0)
	l.rows[1].failed.Set(true)
	for range 40 {
		l.tt.Frame()
		if x, _, _ := l.where(0); math.Abs(x-base) > 0.01 {
			t.Fatalf("with less motion the row of a task that failed is pulled to %.2f from %.2f", x, base)
		}
	}
}

// lingerWindow is a window that shows a word for as long as what Linger makes of a signal is true.
func lingerWindow(t *testing.T, still bool, hold time.Duration, active *ui.Signal[bool]) *ui.Tester {
	t.Helper()
	loadIcons(t)
	env := kit.NewEnv(kit.NewTheme(testSeed, false, still, 1))
	env.Reg.CollectText = true
	tt := ui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			cs := k.Colors()
			lingering := pages.Linger(k, active.Get, hold)
			ui.Column().Style(s.Padding(8)).Children(func() {
				ui.Show(lingering, func() { kit.Label(k, "lingers", kit.Type(kit.BodyMedium), cs.OnSurface) })
			})
		})
	}, 200, 80, ui.TesterOptions{})
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	tt.Frame()
	return tt
}

// What shows how far a task has come is there as long as the task runs, stays for the time that it is told to once the task has ended, and goes. A task that ends and starts
// again before the time is over keeps it.
func TestWhatShowsHowFarATaskHasComeStaysAMomentAfterTheTaskEnded(t *testing.T) {
	active := ui.NewSignal(false)
	tt := lingerWindow(t, false, time.Second, active)
	if shows(tt, "lingers") {
		t.Fatal("what was never active is shown")
	}
	active.Set(true)
	tt.Frame()
	if !shows(tt, "lingers") {
		t.Fatal("what is active is not shown")
	}
	active.Set(false)
	for range 30 {
		tt.Frame()
	}
	if !shows(tt, "lingers") {
		t.Errorf("it went within 500 ms of the end of the task, which it stays for a second after")
	}
	// The task starts again before the time is over: it is shown for another full time after the next end.
	active.Set(true)
	for range 30 {
		tt.Frame()
	}
	active.Set(false)
	for range 45 {
		tt.Frame()
	}
	if !shows(tt, "lingers") {
		t.Errorf("a task that started again and ended 720 ms ago has no more to show: the time begins again at each end")
	}
	for range 40 {
		tt.Frame()
	}
	if shows(tt, "lingers") {
		t.Errorf("it is still shown 1.3 seconds after the task ended, a second is its time")
	}
	// Nothing is left to wait for.
	before := tt.Stats().Frames
	for range 120 {
		tt.Frame()
	}
	if got := tt.Stats().Frames - before; got != 0 || tt.Timers() != 0 {
		t.Errorf("after it went %d frames were drawn, and %d timers are set", got, tt.Timers())
	}
}

// With less motion it is shown while the task is active, and goes with it.
func TestWithLessMotionWhatShowsHowFarATaskHasComeGoesWithTheTask(t *testing.T) {
	active := ui.NewSignal(true)
	tt := lingerWindow(t, true, time.Second, active)
	if !shows(tt, "lingers") {
		t.Fatal("what is active is not shown")
	}
	active.Set(false)
	tt.Frame()
	tt.Frame()
	if shows(tt, "lingers") {
		t.Errorf("with less motion it stays after the task ended")
	}
}
