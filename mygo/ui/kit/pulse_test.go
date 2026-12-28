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

// The pulse of a part that was changed (pulse.go): the part swells once as what it holds changes, goes back PulseHold later, and is still
// where the theme or the desktop asks for less motion. An icon swells to PulseScale and a whole row, which is as wide as the page, to
// PulseRowScale.

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pulsing is a window with the pulse that make makes, which the test reads the scale of.
type pulsing struct {
	*tested
	value *ui.Signal[string]
	pulse *Pulsing
}

func newPulsing(t *testing.T, reduced bool, make func(k Ctx, value func() string) *Pulsing) *pulsing {
	t.Helper()
	return newPulsingOf(t, reduced, reduced, make)
}

// newPulsingOf is newPulsing where the theme asks for less motion, or not, and the desktop does, or not, which are two things.
func newPulsingOf(t *testing.T, theme, desktop bool, make func(k Ctx, value func() string) *Pulsing) *pulsing {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, theme, 1))
	p := &pulsing{value: ui.NewSignal("system")}
	tester := newTester(t, env, func(k Ctx) { p.pulse = make(k, p.value.Get) }, 360, 200, motionOptions(desktop))
	p.tested = &tested{t: t, env: env, tester: tester}
	return p
}

// scale is the scale of the part now: 1 for a part that moves nothing.
func (p *pulsing) scale() float64 {
	if scale := p.pulse.Scale(); scale != nil {
		return float64(scale.Peek())
	}
	return 1
}

// swell changes the value and returns the scale of the part in each of the 56 frames after, about 0.9 s.
func (p *pulsing) swell(to string) []float64 {
	p.t.Helper()
	p.value.Set(to)
	var scales []float64
	for range 56 {
		p.tester.Frame()
		scales = append(scales, p.scale())
	}
	return scales
}

// swells counts how many times the scales went above the level, and how long (in frames) the longest of them lasted.
func swells(scales []float64, level float64) (runs, longest int) {
	run := 0
	for _, scale := range scales {
		if scale > level {
			if run == 0 {
				runs++
			}
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return runs, longest
}

// The part that a changed value has pulse swells to the scale that it is made for on the fast spatial spring, is held for PulseHold and
// goes back on the same spring: once, and the window then asks for no frame and keeps no timer.
func TestThePulseOfAPartSwellsOnceAndGoesBack(t *testing.T) {
	for _, c := range []struct {
		name string
		make func(k Ctx, value func() string) *Pulsing
		to   float64
	}{
		{"an icon", func(k Ctx, value func() string) *Pulsing { return NewPulse(k, value, nil) }, PulseScale},
		{"a row", func(k Ctx, value func() string) *Pulsing { return NewRowPulse(k, value, nil) }, PulseRowScale},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPulsing(t, false, c.make)
			p.tester.Frame()
			if p.pulse == nil {
				t.Fatal("a window that moves has no pulse")
			}
			// What the part is made with is no change.
			for range 20 {
				p.tester.Frame()
				if got := p.scale(); got != 1 {
					t.Fatalf("the part is %.3f of its size before anything changed: the value that it is made with is no change", got)
				}
			}
			scales := p.swell("full")
			peak, at := 0.0, 0
			for i, scale := range scales {
				if scale > peak {
					peak, at = scale, i
				}
			}
			// The spring goes a little past the scale that it is asked for, as that of the action of a snack bar does: by a share of what
			// the part swells by, which is small for a row.
			over := (c.to - 1) * 0.5
			if peak < 1+(c.to-1)*0.85 || peak > c.to+over {
				t.Errorf("the part swelled to %.4f at the most, and it swells to %.3f: %.4f", peak, c.to, scales)
			}
			for i := 1; i <= at; i++ {
				if scales[i] < scales[i-1]-0.0005 {
					t.Errorf("frame %d: the part shrank from %.4f to %.4f on its way to the peak", i, scales[i-1], scales[i])
				}
			}
			level := 1 + (c.to-1)*0.4
			runs, longest := swells(scales, level)
			if runs != 1 {
				t.Errorf("the part swelled %d times, and a change pulses once: %.4f", runs, scales)
			}
			if hold := time.Duration(longest) * 16 * time.Millisecond; hold < PulseHold-32*time.Millisecond || hold > 480*time.Millisecond {
				t.Errorf("the part stayed swollen for %v: it is held for %v and goes back on a fast spring", hold, PulseHold)
			}
			if last := scales[len(scales)-1]; math.Abs(last-1) > 0.002 {
				t.Errorf("the part is %.4f of its size 0.9 s after the change, and it goes back to it", last)
			}
			p.tester.Advance(time.Second)
			if p.tester.Animating() || p.tester.FrameRequested() || p.tester.Timers() != 0 {
				t.Errorf("after the pulse the window asks for frames (animating %v, requested %v) or keeps %d timers", p.tester.Animating(), p.tester.FrameRequested(), p.tester.Timers())
			}
			frames := p.tester.Stats().Frames
			p.tester.Advance(time.Second)
			if got := p.tester.Stats().Frames - frames; got != 0 {
				t.Errorf("%d frames were drawn after the pulse", got)
			}
		})
	}
}

// A row swells less than an icon: it is as wide as the page, and the 12 per cent of an icon would be tens of dp on each side of it, over the
// rows round it.
func TestARowSwellsFarLessThanAnIcon(t *testing.T) {
	if !(PulseRowScale > 1 && PulseRowScale <= 1.04) {
		t.Errorf("a row swells to %.3f: from its size to 4 per cent over it, which is %.1f dp on each side of a row of 360 dp", PulseRowScale, (PulseRowScale-1)*180)
	}
	if PulseRowScale >= PulseScale {
		t.Errorf("a row swells to %.3f and an icon to %.3f", PulseRowScale, PulseScale)
	}
}

// A change that comes while the part pulses takes over from where it is, and the part goes back after the last change: the hold of the first
// change does not take it back from under the second. A change that the pulse is not asked for (when) pulses nothing.
func TestAPulseThatIsAskedAgainTakesOverFromWhereItIsAndTheOnesNotAskedForAreNone(t *testing.T) {
	p := newPulsing(t, false, func(k Ctx, value func() string) *Pulsing {
		return NewPulse(k, value, func(now, _ string) bool { return now != "quiet" })
	})
	p.tester.Frame()
	p.value.Set("quiet")
	for range 30 {
		p.tester.Frame()
		if got := p.scale(); got != 1 {
			t.Fatalf("the part is %.3f of its size for a change that the pulse is not asked for", got)
		}
	}
	p.value.Set("b")
	// The second change comes half way through the hold of the first, while the part is as large as it gets.
	p.tester.Advance(PulseHold / 2)
	if got := p.scale(); got < 1+(PulseScale-1)*0.8 {
		t.Fatalf("the part is %.3f of its size half way through its hold, and it swells to %.2f", got, PulseScale)
	}
	p.value.Set("c")
	previous := p.scale()
	// The hold of the first change ends PulseHold/2 from now, and that of the second PulseHold from now: the part is still swollen as the
	// first would have ended it, a good while into its way back.
	for i := range int((PulseHold/2 + 90*time.Millisecond) / (16 * time.Millisecond)) {
		p.tester.Frame()
		got := p.scale()
		if math.Abs(got-previous) > 0.06 {
			t.Errorf("frame %d after the second change: the part jumped from %.3f to %.3f", i, previous, got)
		}
		previous = got
	}
	if previous < 1+(PulseScale-1)*0.8 {
		t.Errorf("the part is %.3f of its size %v after the second change: the hold of the first change took it back, and the second holds it for %v", previous, PulseHold/2+90*time.Millisecond, PulseHold)
	}
	p.tester.Advance(2 * time.Second)
	if got := p.scale(); math.Abs(got-1) > 0.002 || p.tester.Timers() != 0 {
		t.Errorf("the part is %.4f of its size, with %d timers, after both changes", got, p.tester.Timers())
	}
}

// Where the theme or the desktop asks for less motion the pulse moves nothing: the part shows what changed at once, and nothing asks for a
// frame or keeps a timer.
func TestThePulseMovesNothingWhereTheThemeAsksForLessMotion(t *testing.T) {
	p := newPulsing(t, true, func(k Ctx, value func() string) *Pulsing { return NewRowPulse(k, value, nil) })
	p.tester.Frame()
	for _, scale := range p.swell("b") {
		if scale != 1 {
			t.Fatalf("a part of a theme that asks for less motion is %.4f of its size as its value changes", scale)
		}
	}
	if p.tester.Animating() || p.tester.FrameRequested() || p.tester.Timers() != 0 {
		t.Errorf("a change asked for frames or a timer where the theme asks for less motion")
	}
}

// The motion is read as the value changes and not as the part is made: the setting of the motion is on the page of the settings, whose rows
// are made with the setting that was there before it was changed, and a row that was made where the theme asked for less motion pulses
// where it is then set to full, as the one that was made with full motion does.
func TestThePulseOfAPartMadeWhereTheMotionWasReducedSwellsOnceItIsFull(t *testing.T) {
	p := newPulsingOf(t, true, false, func(k Ctx, value func() string) *Pulsing { return NewRowPulse(k, value, nil) })
	p.tester.Frame()
	p.env.SetTheme(NewTheme(testSeed, false, false, 1))
	p.tester.Frame()
	runs, _ := swells(p.swell("b"), 1.001)
	if runs != 1 {
		t.Errorf("the part swelled %d times where the motion was set to full after it was made", runs)
	}
	// And it goes still again with the setting.
	p.env.SetTheme(NewTheme(testSeed, false, true, 1))
	p.tester.Advance(2 * time.Second)
	if runs, _ := swells(p.swell("c"), 1.001); runs != 0 {
		t.Errorf("the part swelled %d times where the motion was set to reduced again", runs)
	}
}

// A list gives a whole row its pulse (ListItemSpec.Parts): the row swells as a whole where its value changes, so that what is at its edges moves
// toward the sides of the page; the rows round it stay where they are, and the row goes back.
func TestARowOfAListSwellsAsAWholeWhereItsValueChanges(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		name := "moving"
		if reduced {
			name = "still"
		}
		t.Run(name, func(t *testing.T) {
			env := testEnv(t, false)
			env.SetTheme(NewTheme(testSeed, false, reduced, 1))
			value := ui.NewSignal("a")
			other := ui.NewSignal("a")
			tester := newTester(t, env, func(k Ctx) {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					ListGroup(k, func() []ListItemSpec {
						return []ListItemSpec{
							{ID: "one", Title: "row one", Parts: PulsingParts(k, value.Get)},
							{ID: "two", Title: "row two", Parts: PulsingParts(k, other.Get)},
							{ID: "three", Title: "row three"},
						}
					})
				})
			}, 360, 400, motionOptions(reduced))
			tester.Frame()
			left := func(text string) float32 {
				box, ok := tester.Find(text)
				if !ok {
					t.Fatalf("the window does not show %q: %q", text, tester.Texts())
				}
				return box.X
			}
			rest := [3]float32{left("row one"), left("row two"), left("row three")}
			value.Set("b")
			moved := float32(0)
			for range 40 {
				tester.Frame()
				moved = max(moved, rest[0]-left("row one"))
				if got := left("row two"); got != rest[1] {
					t.Fatalf("the row of another value moved from %.2f to %.2f", rest[1], got)
				}
				if got := left("row three"); got != rest[2] {
					t.Fatalf("a row that holds no value moved from %.2f to %.2f", rest[2], got)
				}
			}
			// The title is at the left of a row that is 360 dp wide: the row swells round its middle, which moves it left by what it grows.
			want := float32(PulseRowScale-1) * (180 - rest[0])
			if reduced {
				if moved != 0 {
					t.Errorf("the row swelled by %.2f dp where the theme asks for less motion", moved)
				}
				return
			}
			if moved < want*0.8 || moved > want*1.6 {
				t.Errorf("the title moved %.2f dp to the left at the most as the row swelled, and a row that swells to %.2f moves it %.2f dp", moved, PulseRowScale, want)
			}
			tester.Advance(time.Second)
			if got := left("row one"); math.Abs(float64(got-rest[0])) > 0.01 {
				t.Errorf("the title is at %.2f after the pulse, and was at %.2f", got, rest[0])
			}
			if tester.Animating() || tester.FrameRequested() || tester.Timers() != 0 {
				t.Errorf("after the pulse the window asks for frames or keeps %d timers", tester.Timers())
			}
		})
	}
}
