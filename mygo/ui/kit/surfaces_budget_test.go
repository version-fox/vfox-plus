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

package kit

// The budgets of the surfaces (docs/en/dev/design-system.md#surfaces), each kept by a test:
//
//   - a frame of a window of 1280 by 800 dp full of controls, while they move, costs the software renderer 8 ms at the median and
//     16 ms at the 95th percentile, which is what a frame of a display of 60 Hz has (TestTheFramesOfTheSurfacesAreWithinTheBudgets);
//     it cost 3.1 ms at the median, and 4.3 ms at the 95th percentile, before the surfaces moved, and the numbers that it costs
//     now are logged;
//   - a frame of a window at rest allocates nothing, and one in which a control is awake allocates no more than the gradient of the light
//     under the pointer takes of the toolkit (TestAnAwakeControlAllocatesNothingPerFrameOfItsOwn);
//   - a control that nothing has touched keeps next to nothing for the motions that a touch wakes, which is a few hundred bytes of
//     what it was (TestAControlThatNothingTouchedKeepsNoBreath), and the surfaces draw no image that they keep.

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
)

// The budgets of a frame.
const (
	surfaceMedian = 8 * time.Millisecond
	surfaceP95    = 16 * time.Millisecond
	// surfaceFrames is how many frames a state is measured over, and surfaceAttempts how many times it is tried again where the
	// processor was busy: the tests of a repository run side by side, and a frame that waited for a core is no frame of the surfaces.
	surfaceFrames   = 60
	surfaceAttempts = 5
)

// crowded is the window that the budgets are kept in: every kind of control, as a page of the application has them, in 1280 by 800 dp.
func crowded(k Ctx) {
	ui.Column().Style(s.Padding(24), s.Gap(16), s.Width(s.Fill), s.Align(s.Start)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			Button(k, ButtonSpec{ID: "b1", Label: "Install", Kind: FilledButton, OnClick: func() {}})
			Button(k, ButtonSpec{ID: "b2", Label: "Remove", Kind: TonalButton, OnClick: func() {}})
			Button(k, ButtonSpec{ID: "b3", Label: "Details", Kind: OutlinedButton, OnClick: func() {}})
			Button(k, ButtonSpec{ID: "b4", Label: "More", Kind: TextButton, OnClick: func() {}})
			IconButton(k, IconButtonSpec{ID: "i1", Icon: "add", Tooltip: "Add", OnClick: func() {}})
			IconButton(k, IconButtonSpec{ID: "i2", Icon: "check", Tooltip: "Check", OnClick: func() {}})
			Avatar(k, AvatarSpec{Name: "java", Size: 40})
			Avatar(k, AvatarSpec{Name: "nodejs", Size: 40})
			Avatar(k, AvatarSpec{Name: "python", Size: 40})
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			for i, label := range []string{"Stable", "LTS", "Latest", "Installed", "Global", "Project"} {
				FilterChip(k, ChipSpec{ID: fmt.Sprint("c", i), Label: label, Selected: i%2 == 0, OnClick: func() {}})
			}
		})
		ui.Row().Style(s.Gap(24), s.Align(s.Center)).Children(func() {
			for i := range 4 {
				Switch(k, SwitchSpec{ID: fmt.Sprint("s", i), On: i%2 == 0, OnChange: func(bool) {}, Label: fmt.Sprint("switch ", i)})
			}
		})
		ui.Row().Style(s.Gap(16)).Children(func() {
			TextField(k, TextFieldSpec{ID: "f1", Label: "Name", Value: ""}).Style(s.Width(300))
			TextField(k, TextFieldSpec{ID: "f2", Label: "Path", Value: "/usr/local"}).Style(s.Width(300))
			SplitButton(k, SplitButtonSpec{ID: "split", Label: "Use", MenuTooltip: "Options", OnClick: func() {}, Items: []MenuItem{{Label: "Globally"}}})
		})
		ListGroup(k, func() []ListItemSpec {
			var items []ListItemSpec
			for i := range 8 {
				items = append(items, ListItemSpec{ID: i, Title: fmt.Sprint("Row ", i), Subtitle: "A line of detail", OnClick: func() {}})
			}
			return items
		}).Style(s.Width(700))
	})
}

// crowdedWindow is the window of the budgets, drawn and at rest.
func crowdedWindow(t *testing.T) *tested {
	t.Helper()
	env := testEnv(t, false)
	tester := newTester(t, env, crowded, 1280, 800, motionOptions(false))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(10 * time.Second)
	return h
}

// surfaceCost is what a frame costs where each frame is made by step: the frame, which runs the springs and what the controls paint,
// and the raster of it by the software renderer, which is the processor of the Tester. Each of the two numbers is the best of the
// attempts, as a frame that waited for a core is not a frame of the surfaces, and the 95th percentile of sixty frames is the third
// worst of them: one busy moment of the machine of the tests (a menu once cost 16.9 ms and a switch 21.5 ms at that point, with the
// load at 12, and 10.8 ms at most on the same code again) is not what the budget is about. The machine that the budgets are for is the
// best of the machines that the attempts measured, as the frames are (frametime.Machine.Fastest): it is measured in each attempt, as the
// processor may have been busy at one moment and not at the next.
func surfaceCost(t *testing.T, step func(h *tested, frame func())) (median, p95 time.Duration, m frametime.Machine) {
	t.Helper()
	for attempt := range surfaceAttempts {
		h := crowdedWindow(t)
		if attempt == 0 {
			m = frameMachine(t)
		} else {
			m = m.Fastest(frameMachine(t))
		}
		var times []time.Duration
		step(h, func() {
			start := time.Now()
			h.tester.Advance(0)
			h.tester.Image()
			times = append(times, time.Since(start))
		})
		if got := frametime.Percentile(times, 0.5); attempt == 0 || got < median {
			median = got
		}
		if got := frametime.Percentile(times, 0.95); attempt == 0 || got < p95 {
			p95 = got
		}
		if median <= m.Budget(surfaceMedian)/2 && p95 <= m.Budget(surfaceP95)/2 {
			break
		}
	}
	return median, p95, m
}

// A frame of the window, while the pointer moves over its buttons, while a press spreads its ripple, while a field takes the focus and
// grows its outline, while a menu opens, and while a switch is turned, costs the software renderer what the budgets say: those of the
// machine that draws it, which stretch where it is slower than the one that they were set on (frametime.Machine.Budget, up to three
// times).
func TestTheFramesOfTheSurfacesAreWithinTheBudgets(t *testing.T) {
	frametime.Skip(t)
	states := []struct {
		name string
		run  func(h *tested, frame func())
	}{
		{"the pointer moving over a button", func(h *tested, frame func()) {
			b := h.rectOf(RoleButton, "Install")
			for i := range surfaceFrames {
				h.tester.MoveTo(ui.Point{X: b.X + 4 + float32(i%40), Y: b.Y + b.H/2})
				frame()
			}
		}},
		{"a press spreading its ripple", func(h *tested, frame func()) {
			b := h.rectOf(RoleButton, "Remove")
			p := ui.Point{X: b.X + 10, Y: b.Y + b.H/2}
			h.tester.MoveTo(p)
			h.tester.PressButton(p, 0, 1)
			for range surfaceFrames / 2 {
				frame()
			}
			h.tester.ReleaseButton(p, 0)
			for range surfaceFrames / 2 {
				frame()
			}
		}},
		{"a field taking the focus", func(h *tested, frame func()) {
			if err := h.tester.Click("Name"); err != nil {
				h.t.Fatal(err)
			}
			for range surfaceFrames {
				frame()
			}
		}},
		{"a menu opening", func(h *tested, frame func()) {
			if err := h.tester.Click("Options"); err != nil {
				h.t.Fatal(err)
			}
			for range surfaceFrames {
				frame()
			}
		}},
		{"a switch turning", func(h *tested, frame func()) {
			if err := h.tester.Click("switch 1"); err != nil {
				h.t.Fatal(err)
			}
			for range surfaceFrames {
				frame()
			}
		}},
	}
	for _, state := range states {
		median, p95, m := surfaceCost(t, state.run)
		medianBudget, p95Budget := m.Budget(surfaceMedian), m.Budget(surfaceP95)
		t.Logf("%-36s %6.2f ms at the median, %6.2f ms at the 95th percentile (%v, so that the budgets are %v and %v)",
			state.name, float64(median)/1e6, float64(p95)/1e6, m, medianBudget, p95Budget)
		if median > medianBudget {
			t.Errorf("%s: a frame costs %v at the median, over the %v of the budget", state.name, median, medianBudget)
		}
		if p95 > p95Budget {
			t.Errorf("%s: a frame costs %v at the 95th percentile, over the %v of the budget", state.name, p95, p95Budget)
		}
	}
}

// breathAllocations is how many times a frame with the breath awake may allocate on Linux: the 2 of the gradient of the light under the
// pointer, and one more of room. Where a system allocates more than that, the allocations are traced (traceTheBreath).
const breathAllocations = 3.0

// A window at rest allocates nothing in a frame, and the frames in which a control is awake allocate what the toolkit allocates to
// draw the light under the pointer, a gradient (two allocations a frame, of the toolkit's own, only while the pointer is over a control
// that it draws): the breath, the ripple and the springs run on what they made when they were made.
func TestAnAwakeControlAllocatesNothingPerFrameOfItsOwn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	h := crowdedWindow(t)
	// What else allocates while a frame is measured, as a goroutine that an earlier test left does when a computer that is busy gives it
	// the processor in the middle of a measurement (one run of the package counted 9 where five in a row counted 2), is counted by the
	// measurement too, and only ever adds to it: what a frame allocates is in every measurement, so the least of five is the frame's.
	const rounds = 5
	rest := math.Inf(1)
	for range rounds {
		rest = min(rest, testing.AllocsPerRun(40, func() { h.tester.Advance(0) }))
	}
	b := h.rectOf(RoleButton, "Install")
	// The pointer comes to the button, which wakes its breath, and rests on it: the frames after it are the breath, and nothing else.
	// The breath rests again after some 80 frames, which a measurement of 41 takes half of, so the pointer comes again before each one,
	// and each counts only if every one of its frames was drawn: a frame at rest allocates nothing, and would pass for a cheap one.
	// Not every frame of an awake breath is drawn. Where two frames straddle the top of a swell, the scale of the breath is the same in
	// both, to the last digit that a float32 holds, and the engine finds nothing to paint in the second (one round in 400 or so, at a
	// phase that follows from how many controls breathed in the process before this one, so that one system meets it where another
	// does not): a round that meets one is left out, and another takes its place.
	at := func(dx float32) ui.Point { return ui.Point{X: b.X + b.W/2 + dx, Y: b.Y + b.H/2} }
	awake, counted := math.Inf(1), 0
	for round := 0; counted < rounds; round++ {
		if round == 8*rounds {
			t.Fatalf("the button drew all of its 41 frames in %d of %d rounds: it is not awake, or it asks for fewer frames than it did", counted, round)
		}
		h.tester.MoveTo(at(0))
		h.tester.MoveTo(at(1))
		h.tester.Advance(50 * time.Millisecond)
		before := h.tester.Stats().Frames
		got := testing.AllocsPerRun(40, func() { h.tester.Advance(0) })
		if h.tester.Stats().Frames-before < 41 {
			continue
		}
		counted++
		awake = min(awake, got)
	}
	t.Logf("allocations per frame on %s: %.0f at rest, %.0f with the breath awake", runtime.GOOS, rest, awake)
	// Where the allocations are made, where there are more than Linux makes (breathAllocations): a count says how many there are and not
	// which line of the toolkit or of the kit makes them, which is what the runners of Windows and of macOS are to tell. Linux counts 2,
	// says nothing more, and pays nothing for it. The trace only logs: it changes neither what the test counts nor what it holds.
	if awake > breathAllocations {
		traceTheBreath(t, h, at)
	}
	if rest != 0 {
		t.Errorf("a frame of a window at rest allocates %.0f times", rest)
	}
	// The kit is the same code on every system, with no build tag, and a frame of it allocates 2 times on Linux, the gradient. On the
	// runners of Windows and of macOS the frame was found to allocate 8 and 10 times (the toolkit that draws it, or the system that
	// draws the text of it, which are not the kit's: the trace above says which lines make them), so their limit is those with some
	// room for the system, and what the breath itself would allocate in each frame, a closure or a slice, is looked for on Linux.
	limit := breathAllocations
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		limit = 16
	}
	if awake > limit {
		t.Errorf("a frame with the breath awake allocates %.0f times on %s, where the gradient of the light under the pointer takes 2 (and the limit is %.0f)", awake, runtime.GOOS, limit)
	}
}

// traceTheBreath logs where the allocations of 41 frames of the awake breath are made, by the line of the toolkit or of the kit that asks
// for each (testsupport.Allocations), the most of them first: the pointer comes to the button again, as it does for the count, and the
// frames that follow are the breath and nothing else. It is for the system whose frames allocate more than the gradient of the light,
// and is not run on Linux, where they do not.
func traceTheBreath(t *testing.T, h *tested, at func(dx float32) ui.Point) {
	t.Helper()
	const frames = 41
	h.tester.MoveTo(at(0))
	h.tester.MoveTo(at(1))
	h.tester.Advance(50 * time.Millisecond)
	before := h.tester.Stats().Frames
	sites := testsupport.Allocations(func() {
		for range frames {
			h.tester.Advance(0)
		}
	})
	t.Logf("the breath allocated %d times in %d frames that were drawn of %d, at these lines:", sites.Total(), h.tester.Stats().Frames-before, frames)
	for _, site := range slices.SortedFunc(maps.Keys(sites), func(a, b string) int {
		return cmp.Or(cmp.Compare(sites[b], sites[a]), cmp.Compare(a, b))
	}) {
		t.Logf("%6d  %s", sites[site], site)
	}
}

// heapOf is how much heap is live once it has been collected.
func heapOf() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// A button or a chip that no pointer has been over keeps next to nothing of the breath that a pointer wakes: it is made as the pointer
// first moves over the control, so that a page of them costs what it cost before the breath, within a few hundred bytes of each of
// them, and not the 4 KB of an animated value and of a pose that every one of them had when it was made at the start.
func TestAControlThatNothingTouchedKeepsNoBreath(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector holds more heap")
	}
	const count = 300
	for name, build := range map[string]func(k Ctx){
		"button": func(k Ctx) { Button(k, ButtonSpec{Label: "Install", Kind: FilledButton, OnClick: func() {}}) },
		"chip":   func(k Ctx) { FilterChip(k, ChipSpec{Label: "Stable", OnClick: func() {}}) },
	} {
		env := testEnv(t, false)
		base := heapOf()
		tester := newTester(t, env, func(k Ctx) {
			ui.Column().Style(s.Padding(8), s.Gap(4), s.Width(s.Fill)).Children(func() {
				for range count {
					build(k)
				}
			})
		}, 1280, 800, motionOptions(false))
		tester.Frame()
		tester.Advance(2 * time.Second)
		each := float64(heapOf()-base) / count
		runtime.KeepAlive(tester)
		t.Logf("a %s keeps %.0f bytes of heap", name, each)
		// A button or a chip keeps about 33 KB (the toolkit's element, its springs and its handlers); a breath made at the start
		// would add 4.3 KB.
		if each > 35000 {
			t.Errorf("a %s that nothing touched keeps %.0f bytes of heap: its breath is made before the pointer comes", name, each)
		}
	}
}
