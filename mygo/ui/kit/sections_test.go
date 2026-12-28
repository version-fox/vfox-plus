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

// The icon of a setting that pulses, the sections of a page that come in on their turn, and the numbering of the parts that arrive with
// a page (docs/en/dev/design-system.md#settings-in-motion): what the settings of the desktop and of the phone app are made of, in the kit
// for both.

import (
	"fmt"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An icon that pulses swells once as the setting that the row holds changes, to PulseScale and on, and goes back to its size a little later;
// it does not as the row is made, nor for a change that the test of the pulse says is none; the test is told of the scale of the icon, by its
// name; where the theme or the desktop asks for less motion nothing moves; and the window asks for no frame once it has pulsed.
func TestAnIconThatPulsesSwellsOnceWhenTheSettingThatItHoldsChanges(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		seen := map[string]*ui.Animated{}
		PulsingIconSeen = func(name string, scale *ui.Animated) { seen[name] = scale }
		t.Cleanup(func() { PulsingIconSeen = nil })
		env := testEnv(t, false)
		env.SetTheme(NewTheme(testSeed, false, reduced, 1))
		value := ui.NewSignal("a")
		tester := newTester(t, env, func(k Ctx) {
			cs := k.Colors()
			ui.Row().Style(s.Padding(16), s.Gap(16), k.Background(cs.Surface)).Children(func() {
				PulsingIcon(k, "check", value.Get)(func() Color { return cs.OnSurface })
				PulseIconOn(k, "other", Icon(k, "add", 24, cs.OnSurface, 0), value.Get, func(now, _ string) bool { return now == "c" })
			})
		}, 200, 80, motionOptions(reduced))
		tester.Advance(time.Second)
		check, other := seen["check"], seen["other"]
		if check == nil || other == nil || len(seen) != 2 {
			t.Fatalf("reduced %v: the test is told of the scales of %d icons, by name, want check and other", reduced, len(seen))
		}
		if check.Peek() != 1 || other.Peek() != 1 {
			t.Errorf("reduced %v: the icons are at %v and %v as the row is made, want 1: a row that is made is no change", reduced, check.Peek(), other.Peek())
		}
		primRests(t, tester, "the row has been made")

		// The two ask for the pulse: the first for each change, the other for the change to "c" only.
		for _, c := range []struct {
			to           string
			check, other bool
		}{{"b", true, false}, {"c", true, true}, {"a", true, false}} {
			value.Set(c.to)
			peaks := [2]float64{1, 1}
			primSteps(tester, 70, func() {
				peaks[0], peaks[1] = max(peaks[0], float64(check.Peek())), max(peaks[1], float64(other.Peek()))
			})
			t.Logf("reduced %v, to %q: the icons swelled to %.3f and %.3f of their size, a pulse is %.2f", reduced, c.to, peaks[0], peaks[1], PulseScale)
			for i, want := range []bool{c.check, c.other} {
				swelled := peaks[i] >= float64(PulseScale)-0.02
				switch {
				case reduced && peaks[i] != 1:
					t.Errorf("reduced, to %q, icon %d: it swelled to %.3f where the theme asks for less motion", c.to, i, peaks[i])
				case !reduced && swelled != want:
					t.Errorf("to %q, icon %d: it swelled to %.3f, which is a pulse: %v, want %v (a pulse is %.2f)", c.to, i, peaks[i], swelled, want, PulseScale)
				}
			}
			if check.Peek() != 1 || other.Peek() != 1 {
				t.Errorf("reduced %v, to %q: the icons are at %v and %v a second after, want 1", reduced, c.to, check.Peek(), other.Peek())
			}
			primRests(t, tester, fmt.Sprintf("the setting went to %q", c.to))
		}
	}
}

// sections is a window of sections that come in as the page is made, which the tests read as how far each is below a label that does not move.
type sections struct {
	t      *testing.T
	tester *ui.Tester
}

// below is how far the label of a section is below the label above the sections, in dp.
func (h *sections) below(label string) float32 {
	h.t.Helper()
	ref, ok := primTop(h.tester, "above the sections")
	if !ok {
		h.t.Fatalf("the window does not show the label above the sections: %q", h.tester.Texts())
	}
	y, ok := primTop(h.tester, label)
	if !ok {
		h.t.Fatalf("the window does not show %q: %q", label, h.tester.Texts())
	}
	return y - ref
}

// newSections makes the window of ten sections that the numbers of build have rise, in a column that is as wide as the page.
func newSections(t *testing.T, reduced bool, build func(k Ctx, i int) ui.Element) *sections {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			Label(k, "above the sections", Type(BodyMedium), k.Colors().OnSurface)
			for i := range 10 {
				build(k, i)
			}
		})
	}, 360, 800, motionOptions(reduced))
	return &sections{t: t, tester: tester}
}

// A section that rises on its turn is as wide as the page, comes in StaggerRise dp below its place, the first eight of them each StaggerStep
// after the one before, and the others are in their places from the start; it makes no layer, and the window asks for no frame once they
// are in their places; where the theme or the desktop asks for less motion they are in their places in the first frame.
func TestASectionRisesOnItsTurnAndIsAsWideAsThePage(t *testing.T) {
	build := func(k Ctx, i int) ui.Element {
		return RisingSection(k, i, func() {
			Label(k, fmt.Sprint("section ", i), Type(BodyMedium), k.Colors().OnSurface)
			wide := ui.Box().Style(s.Width(s.Fill), s.Height(4))
			wide.Label(fmt.Sprint("wide ", i))
		})
	}
	rest := newSections(t, true, build)
	rest.tester.Frame()
	moving := newSections(t, false, build)
	moving.tester.Frame()
	for i := range 10 {
		label := fmt.Sprint("section ", i)
		want := float32(0)
		if i < StaggerMax {
			want = StaggerRise
		}
		if got := moving.below(label) - rest.below(label); math.Abs(float64(got-want)) > 0.6 {
			t.Errorf("section %d starts %.1f dp from its place, want %.0f", i, got, want)
		}
		if box, ok := moving.tester.Find(fmt.Sprint("wide ", i)); !ok || math.Abs(float64(box.W-360)) > 0.01 {
			t.Errorf("section %d is %.1f dp wide, as wide as the page is 360", i, box.W)
		}
	}
	layers := moving.tester.Stats().Layers
	primSteps(moving.tester, 10, func() {})
	nearer := moving.below("section 7") - rest.below("section 7")
	if nearer > StaggerRise {
		t.Errorf("the eighth section is %.1f dp from its place after ten frames", nearer)
	}
	moving.tester.Advance(2 * time.Second)
	for i := range 10 {
		if got := moving.below(fmt.Sprint("section ", i)) - rest.below(fmt.Sprint("section ", i)); math.Abs(float64(got)) > 0.01 {
			t.Errorf("section %d is %.2f dp from its place after the rise", i, got)
		}
	}
	primRests(t, moving.tester, "the sections have come in")
	if got := moving.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were made as the sections rose: the rise is a pose, which makes none", got)
	}
	// Where the theme asks for less motion they are in their places in the first frame, and no frame is asked for.
	still := newSections(t, true, build)
	still.tester.Frame()
	for i := range 10 {
		if got := still.below(fmt.Sprint("section ", i)) - rest.below(fmt.Sprint("section ", i)); got != 0 {
			t.Errorf("section %d is %.2f dp from its place where the theme asks for less motion", i, got)
		}
	}
	primRests(t, still.tester, "the sections are in their places")
}

// The parts of a page are numbered as they are made: the first eight rise one after another, a part that is made later within the entrance of
// the page takes the next number, and one that is made after it is in its place at once; a block is a column without a width, and a section
// the column of the page.
func TestThePartsOfAPageAreNumberedAsTheyAreMadeAndOnlyThoseOfItsEntranceRise(t *testing.T) {
	// Each window has its own signals: the window that rests has all of the parts from the start, as the others are in their places.
	type page struct {
		*sections
		soon, late *ui.Signal[bool]
	}
	environment := func(reduced bool) page {
		soon, late := ui.NewSignal(reduced), ui.NewSignal(reduced)
		env := testEnv(t, false)
		env.SetTheme(NewTheme(testSeed, false, reduced, 1))
		tester := newTester(t, env, func(k Ctx) {
			in := &Arrivals{}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				Label(k, "above the sections", Type(BodyMedium), k.Colors().OnSurface)
				in.Section(k, func() { Label(k, "section 0", Type(BodyMedium), k.Colors().OnSurface) })
				in.Rise(k, Label(k, "section 1", Type(BodyMedium), k.Colors().OnSurface))
				in.Block(k, func() { Label(k, "section 2", Type(BodyMedium), k.Colors().OnSurface) })
				ui.Show(soon.Get, func() { in.Section(k, func() { Label(k, "section 3", Type(BodyMedium), k.Colors().OnSurface) }) })
				ui.Show(late.Get, func() { in.Rise(k, Label(k, "section 4", Type(BodyMedium), k.Colors().OnSurface)) })
			})
		}, 360, 400, motionOptions(reduced))
		return page{sections: &sections{t: t, tester: tester}, soon: soon, late: late}
	}
	rest := environment(true)
	rest.tester.Advance(2 * time.Second)
	moving := environment(false)
	moving.tester.Frame()
	off := func(i int) float32 {
		label := fmt.Sprint("section ", i)
		return moving.below(label) - rest.below(label)
	}
	for i := range 3 {
		if got := off(i); math.Abs(float64(got-StaggerRise)) > 0.6 {
			t.Errorf("the part %d of the page starts %.1f dp from its place, want %d", i, got, StaggerRise)
		}
	}
	// A part that is made half a second in, in the entrance of the page, takes the number after the three, and rises after them.
	moving.tester.Advance(500 * time.Millisecond)
	moving.soon.Set(true)
	moving.tester.Frame()
	if got := off(3); math.Abs(float64(got-StaggerRise)) > 0.6 {
		t.Errorf("the part made within the entrance of the page starts %.1f dp from its place, want %d", got, StaggerRise)
	}
	// One that is made after the entrance of the page is in its place at once.
	moving.tester.Advance(2 * time.Second)
	moving.late.Set(true)
	moving.tester.Frame()
	if got := off(4); math.Abs(float64(got)) > 0.01 {
		t.Errorf("the part made after the entrance of the page starts %.1f dp from its place, want none", got)
	}
	moving.tester.Advance(2 * time.Second)
	for i := range 5 {
		if got := off(i); math.Abs(float64(got)) > 0.01 {
			t.Errorf("the part %d of the page is %.2f dp from its place after the rise", i, got)
		}
	}
	primRests(t, moving.tester, "the parts of the page have come in")
}
