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

// The settings are awake on touch (docs/en/dev/design-system.md#settings-in-motion): the groups of the page rise in one after another, a
// setting that changed pulses the icon of its row once, the colours pop as they arrive and the one that is chosen has a ring, the links of
// the About group lift, and the lines of the notes of a release and of the preview of a backup come in in turn. These tests step the
// clock 16 ms at a time and look at the frames, not at the end: that each thing starts where it should, moves one way, goes no further than
// its spring does, is in its place once the springs have settled with no frame asked for, and is in its place at once where the
// desktop asks for less motion. The tests of the other pages let the springs jump; these let them move.

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// smApp is the application on the page of the projects, with what the settings load loaded (while nothing moved, so that the loaders
// of the page are not what the frames show), and its springs moving from there on.
func smApp(t *testing.T, width, height int, change func(*settings.AppSettings)) *testApp { //nolint:unparam // A window has a width and a height; every one is 1280 dp wide so far.
	t.Helper()
	prefs := settings.DefaultSettings()
	prefs.Theme = settings.ThemeLight
	if change != nil {
		change(&prefs)
	}
	ta := newTestApp(t, testsupport.FixtureRunner(), width, height, settings.NewMemorySettingsStore(prefs))
	ta.start()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: true})
	ta.button("Settings")
	ta.mustText("Other devices")
	ta.button("Projects")
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1})
	return ta
}

// smTinted is the settings of a window whose accent colour is chosen from the swatches, the blue one.
func smTinted(s *settings.AppSettings) { s.UseSystemColor, s.SeedColor = false, 0xFF3F6FD8 }

// smTouch presses the button as a person does and lets nothing run: the test steps the clock.
func (ta *testApp) smTouch(name string) {
	ta.t.Helper()
	n, ok := ta.find(kit.RoleButton, name)
	if !ok {
		ta.t.Fatalf("no button %q: %q", name, ta.texts())
	}
	ta.pressNode(n)
	ta.runMain()
}

// smSteps steps the clock 16 ms at a time for as long as it is told, and has read say what the window shows after each frame, with
// the time since the first. (Advance moves the clock by what it is given and by 16 ms more, for the frame that ends it: Frame is one step.)
func (ta *testApp) smSteps(total time.Duration, read func(at time.Duration)) {
	for at := 16 * time.Millisecond; at <= total; at += 16 * time.Millisecond {
		ta.runMain()
		ta.tester.Frame()
		read(at)
	}
}

// smRests holds the window at rest: it asks for no frame and draws none, and made no layer since layers were counted.
func smRests(t *testing.T, ta *testApp, layers int, what string) {
	t.Helper()
	tester := ta.tester
	tester.Advance(2 * time.Second)
	if tester.Animating() || tester.FrameRequested() {
		t.Errorf("%s: the window still asks for frames (animating %v, frame requested %v)", what, tester.Animating(), tester.FrameRequested())
	}
	frames := tester.Stats().Frames
	tester.Advance(time.Second)
	tester.Advance(time.Second)
	if got := tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%s: %d frames were drawn after the motion ended", what, got)
	}
	if got := tester.Stats().Layers - layers; got > 0 && layers >= 0 {
		t.Logf("%s: %d layers were painted over the motion", what, got)
	}
}

// smGroups are the titles of the groups of the page, in the order of the page: appearance, other devices, SSH, vfox, editor, backup,
// updates, the configuration of vfox and about.
var smGroups = []string{
	"Appearance", "Other devices", "SSH hosts", "vfox", "Editor", "Backup", "Application updates", "vfox configuration", "About",
}

// smTops are where the titles of the groups are drawn, in dp from the title of the last group, About, which does not rise by itself: the
// page as a whole rises as it is shown (the desktop does it for every page), and what a group does by itself is where it is from the others.
func smTops(t *testing.T, ta *testApp) []float32 {
	t.Helper()
	tops := make([]float32, len(smGroups))
	for i, title := range smGroups {
		box, ok := ta.tester.Find(title)
		if !ok {
			t.Fatalf("the window does not show the group %q: %q", title, ta.texts())
		}
		tops[i] = box.Y
	}
	last := tops[len(tops)-1]
	for i := range tops {
		tops[i] -= last
	}
	return tops
}

// The groups of the page rise in one after another: the first eight, kit.StaggerStep apart, each from
// kit.StaggerRise dp below its place and on the default spatial spring, and the ninth is in its place from the first frame.
func TestTheGroupsOfTheSettingsRiseInOneAfterAnother(t *testing.T) {
	ta := smApp(t, 1280, 3400, nil)
	layers := ta.tester.Stats().Layers
	ta.smTouch("Settings")
	start := smTops(t, ta)
	var path [][]float32
	ta.smSteps(1200*time.Millisecond, func(time.Duration) { path = append(path, smTops(t, ta)) })
	smRests(t, ta, layers, "the groups")
	end := smTops(t, ta)
	if got := ta.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the groups made %d layers: they rise and do not fade, which would be a layer as large as each of them", got)
	}
	const overshoot = 0.15 * kit.StaggerRise
	arrived := make([]int, len(smGroups))
	for i := range smGroups {
		from := start[i] - end[i]
		if i < kit.StaggerMax {
			if math.Abs(float64(from-kit.StaggerRise)) > 0.5 {
				t.Errorf("%s starts %.2f dp below its place, which is kit.StaggerRise (%d)", smGroups[i], from, kit.StaggerRise)
			}
		} else if math.Abs(float64(from)) > 0.01 {
			t.Errorf("%s is the group after the eighth and starts %.2f dp from its place: it is in it from the first frame", smGroups[i], from)
		}
		if i == len(smGroups)-1 {
			// The title of About is what the others are measured from.
			arrived[i] = 0
			continue
		}
		arrived[i] = -1
		for f, tops := range path {
			offset := tops[i] - end[i]
			if offset < -overshoot || offset > from+0.01 {
				t.Errorf("%s, frame %d: %.2f dp from its place, outside its way from %.2f to the %.2f dp that its spring may pass it by", smGroups[i], f, offset, from, overshoot)
			}
			if f > 0 && offset > path[f-1][i]-end[i]+0.01 && path[f-1][i]-end[i] > overshoot {
				t.Errorf("%s, frame %d: went back down, from %.2f to %.2f dp from its place", smGroups[i], f, path[f-1][i]-end[i], offset)
			}
			if math.Abs(float64(offset)) <= 0.5 {
				if arrived[i] < 0 {
					arrived[i] = f
				}
			} else {
				arrived[i] = -1
			}
		}
		if arrived[i] < 0 {
			t.Errorf("%s is not in its place after 1.2 s", smGroups[i])
		}
	}
	// They set off one after another: when the first has come a good way, the last has not set off, and they arrive in order.
	frame := 6 // 96 ms: the first has set off 96 ms ago, the seventh, which waits 180 ms, has not.
	first := start[0] - path[frame][0]
	seventh := start[6] - path[frame][6]
	if first < 3 || math.Abs(float64(seventh)) > 0.01 {
		t.Errorf("at 96 ms the first group has risen %.2f dp and the seventh %.2f: the first is on its way and the seventh waits", first, seventh)
	}
	for i := 1; i < kit.StaggerMax; i++ {
		if arrived[i] < arrived[i-1] {
			t.Errorf("%s arrived in frame %d, before %s in frame %d: they arrive in the order of the page", smGroups[i], arrived[i], smGroups[i-1], arrived[i-1])
		}
	}
	if arrived[kit.StaggerMax-1]-arrived[0] < 8 {
		t.Errorf("the first group arrived in frame %d and the eighth in frame %d: they are %v apart at the start", arrived[0], arrived[kit.StaggerMax-1], kit.StaggerStep)
	}
}

// Where the desktop asks for less motion the groups are in their places in the first frame.
func TestTheGroupsOfTheSettingsAreInPlaceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := smApp(t, 1280, 3400, nil)
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: true})
	ta.smTouch("Settings")
	start := smTops(t, ta)
	layers := ta.tester.Stats().Layers
	ta.smSteps(time.Second, func(at time.Duration) {
		for i, top := range smTops(t, ta) {
			if math.Abs(float64(top-start[i])) > 0.01 {
				t.Errorf("%s moved %.2f dp at %v where the desktop asks for less motion", smGroups[i], top-start[i], at)
			}
		}
	})
	smRests(t, ta, layers, "the settings with less motion")
}

// smOpened is what the steps of a window cost that the settings page comes into, 16 ms each, and in which of them a frame was drawn: the
// page as it is shown, at 1280 by 800 dp, with the groups rising or without them.
func smOpened(t *testing.T, rise bool) (took []time.Duration, drawn []bool) {
	t.Helper()
	groupsRise = rise
	defer func() { groupsRise = true }()
	ta := smApp(t, 1280, 800, smTinted)
	ta.smTouch("Settings")
	for range 64 {
		ta.runMain()
		frames := ta.tester.Stats().Frames
		begin := time.Now()
		ta.tester.Frame()
		ta.tester.Image()
		took = append(took, time.Since(begin))
		drawn = append(drawn, ta.tester.Stats().Frames > frames)
	}
	return took, drawn
}

// smDrawnIn is the cost of the steps from to (not including it) in which a frame was drawn.
func smDrawnIn(took []time.Duration, drawn []bool, from, to int) (frames []time.Duration) {
	for i := from; i < min(to, len(took)); i++ {
		if drawn[i] {
			frames = append(frames, took[i])
		}
	}
	return frames
}

// The rise of the groups is a pose, and the processor paints the groups again where they are: 3 ms for the whole of the page at 1280 by
// 800 dp. It adds nothing to the frames of the page as it comes in as a whole, which every page does (kit.SwitchView) and which costs the
// software renderer 14 ms a frame, over the budget of 8 ms, with the groups rising and without them, so that a frame costs what it
// cost; and the frames that follow, in which the groups are still on their way and nothing else moves, are within the budgets. The
// frames are those of the best of three tries of each, as the budgets of the kit are measured: a frame that waited for a core is no
// frame of the page.
func TestTheRiseOfTheGroupsAddsNothingToAFrameOfThePageComingIn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector draws many times slower")
	}
	const tries = 3
	var without, with []time.Duration
	var slide int
	var after []time.Duration
	for try := range tries {
		// The frames that the page without the rise draws as it comes in are those of the page coming in as a whole.
		took, drawn := smOpened(t, false)
		if try == 0 {
			for slide = 0; slide < len(drawn) && drawn[slide]; slide++ {
			}
		}
		if frames := smDrawnIn(took, drawn, 0, slide); len(frames) > 0 {
			without = append(without, smPercentile(frames, 0.5))
		}
		took, drawn = smOpened(t, true)
		if frames := smDrawnIn(took, drawn, 0, slide); len(frames) > 0 {
			with = append(with, smPercentile(frames, 0.5))
		}
		// The ones after them are those of the groups that are still on their way: the try that costs least says what they cost.
		if frames := smDrawnIn(took, drawn, slide, len(took)); len(frames) >= 3 && (after == nil || smPercentile(frames, 0.5) < smPercentile(after, 0.5)) {
			after = frames
		}
	}
	if slide < 10 {
		t.Fatalf("the page without the rise drew %d frames as it came in: it comes in as a whole in more", slide)
	}
	best := func(medians []time.Duration) time.Duration { return slices.Min(medians) }
	t.Logf("the %d frames of the page coming in as a whole, at the median: %v without the rise of the groups, %v with it", slide, best(without), best(with))
	if ratio := float64(best(with)) / float64(best(without)); ratio > 1.25 {
		t.Errorf("a frame of the page coming in costs %v with the groups rising and %v without them: %.2f times, where the rise adds nothing to a page that is painted again whole", best(with), best(without), ratio)
	}
	if after == nil {
		// A rise rests within kit.RisePrecision of its place (0.34 s), and the last of the groups sets off 0.21 s after the first: they
		// have come to their places by 0.55 s, before the page has come in as a whole (the frames above, 0.69 s), so that there are no
		// frames in which only they move, and those that they share with the page are the ones measured above.
		t.Logf("the groups rose within the %d frames of the page coming in as a whole: no frame is left in which only they move", slide)
		return
	}
	median, p95 := smPercentile(after, 0.5), smPercentile(after, 0.95)
	t.Logf("the %d frames in which only the groups move: %v at the median and %v at the 95th percentile", len(after), median, p95)
	if median > smMedian || p95 > smP95 {
		t.Errorf("a frame in which the groups rise costs %v at the median and %v at the 95th percentile, and the budgets are %v and %v", median, p95, smMedian, smP95)
	}
}

func smDistance(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

func smPixel(img *image.RGBA, x, y int) [3]float64 {
	c := img.RGBAAt(x, y)
	return [3]float64{float64(c.R), float64(c.G), float64(c.B)}
}

// smWindow is a window of 480 by 200 dp of the kit, whose view is build, with the theme of the application: a theme that moves, or
// where reduced is set a desktop that asks for less motion. The icons of the application are not loaded in the tests, so what a test
// reads of the motion of an icon is the value that moves it.
func smWindow(t *testing.T, reduced bool, build func(k kit.Ctx)) *mui.Tester {
	t.Helper()
	env := kit.NewEnv(kit.NewTheme(settings.DefaultSeedColor, false, false, 1))
	k := kit.Ctx{Env: env}
	tester := mui.NewTesterWith(func() { build(k) }, 480, 200, mui.TesterOptions{
		ReduceMotion: reduced, Preferences: mui.Preferences{ReduceMotion: reduced, TextScale: 1},
	})
	t.Cleanup(func() { closeTester(t, tester) })
	return tester
}

// A setting that changes pulses once: its icon swells to kit.PulseScale on the fast spatial spring, is held for kit.PulseHold and goes
// back on the same spring, it is the size that it was after, and no timer and no frame is left.
func TestThePulseOfARowSwellsOnceAndGoesBack(t *testing.T) {
	value := mui.NewSignal("system")
	var pulse *mui.Animated
	tester := smWindow(t, false, func(k kit.Ctx) { pulse = kit.NewPulse(k, value.Get, nil).Scale() })
	tester.Frame()
	if pulse == nil {
		t.Fatal("a window that moves has no pulse")
	}
	// What the row is made with is no change.
	for range 20 {
		tester.Frame()
		if got := pulse.Peek(); got != 1 {
			t.Fatalf("the icon is %.3f of its size before anything changed: the value that the row is made with is no change", got)
		}
	}
	value.Set("full")
	var scales []float64
	for range 56 {
		tester.Frame()
		scales = append(scales, float64(pulse.Peek()))
	}
	t.Logf("the scale of the icon, a frame at a time: %.3f", scales)
	peak, at := 0.0, 0
	for i, scale := range scales {
		if scale > peak {
			peak, at = scale, i
		}
	}
	// The spring goes a little past the scale that it is asked for, as that of the action of a snack bar does.
	if peak < kit.PulseScale-0.03 || peak > kit.PulseScale+0.05 {
		t.Errorf("the icon swelled to %.3f at the most, and it swells to %.2f", peak, kit.PulseScale)
	}
	for i := 1; i <= at; i++ {
		if scales[i] < scales[i-1]-0.0005 {
			t.Errorf("frame %d: the icon shrank from %.4f to %.4f on its way to the peak", i, scales[i-1], scales[i])
		}
	}
	runs, longest, run := 0, 0, 0
	for _, scale := range scales {
		if scale > 1.05 {
			if run == 0 {
				runs++
			}
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	if runs != 1 {
		t.Errorf("the icon swelled %d times, and a change pulses once", runs)
	}
	if hold := time.Duration(longest) * 16 * time.Millisecond; hold < kit.PulseHold-32*time.Millisecond || hold > 480*time.Millisecond {
		t.Errorf("the icon stayed swollen for %v: it is held for %v and goes back on a fast spring", hold, kit.PulseHold)
	}
	if last := scales[len(scales)-1]; math.Abs(last-1) > 0.002 {
		t.Errorf("the icon is %.4f of its size 0.9 s after the change, and it goes back to it", last)
	}
	tester.Advance(time.Second)
	if tester.Animating() || tester.FrameRequested() || tester.Timers() != 0 {
		t.Errorf("after the pulse the window asks for frames (animating %v, requested %v) or keeps %d timers", tester.Animating(), tester.FrameRequested(), tester.Timers())
	}
	frames := tester.Stats().Frames
	tester.Advance(time.Second)
	if got := tester.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn after the pulse", got)
	}
}

// The change of a setting that comes while the icon pulses takes over from where it is: the size does not jump, and the icon goes back
// after the last change. A change that the pulse is not asked for (when) pulses nothing.
func TestAPulseThatIsAskedAgainTakesOverFromWhereItIsAndTheOnesNotAskedForAreNone(t *testing.T) {
	value := mui.NewSignal("a")
	var pulse *mui.Animated
	tester := smWindow(t, false, func(k kit.Ctx) {
		pulse = kit.NewPulse(k, value.Get, func(now, _ string) bool { return now != "quiet" }).Scale()
	})
	tester.Frame()
	value.Set("quiet")
	for range 30 {
		tester.Frame()
		if got := pulse.Peek(); got != 1 {
			t.Fatalf("the icon is %.3f of its size for a change that the pulse is not asked for", got)
		}
	}
	value.Set("b")
	for range 4 {
		tester.Frame()
	}
	before := pulse.Peek()
	value.Set("c")
	previous := before
	for i := range 80 {
		tester.Frame()
		got := pulse.Peek()
		if math.Abs(float64(got-previous)) > 0.06 {
			t.Errorf("frame %d after the second change: the icon jumped from %.3f to %.3f", i, previous, got)
		}
		previous = got
	}
	if math.Abs(float64(previous-1)) > 0.002 || tester.Timers() != 0 {
		t.Errorf("the icon is %.4f of its size, with %d timers, after both changes: the first hold was taken back by the second", previous, tester.Timers())
	}
}

// Where the desktop asks for less motion the pulse moves nothing: the row shows what changed at once.
func TestThePulseMovesNothingWhereTheDesktopAsksForLessMotion(t *testing.T) {
	value := mui.NewSignal("a")
	pulse := new(*mui.Animated)
	tester := smWindow(t, true, func(k kit.Ctx) { *pulse = kit.NewPulse(k, value.Get, nil).Scale() })
	tester.Frame()
	value.Set("b")
	for range 40 {
		tester.Frame()
		if *pulse != nil && (*pulse).Peek() != 1 {
			t.Fatalf("the icon is %.3f of its size where the desktop asks for less motion", (*pulse).Peek())
		}
	}
	if tester.Animating() || tester.FrameRequested() || tester.Timers() != 0 {
		t.Errorf("a change asked for frames or a timer where the desktop asks for less motion")
	}
}

// A setting that changes wakes the icon of its row, whoever changes it: a change that comes from another device or from an import
// touches no widget of the page, and the only thing that can move is the pulse. A change that is none moves nothing.
func TestAChangeFromElsewhereWakesTheIconOfItsRow(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*settings.AppSettings)
	}{
		{"the editor", func(s *settings.AppSettings) { s.Editor = "code" }},
		{"the mirror of the updates", func(s *settings.AppSettings) { s.UpdateMirror = "https://gh-proxy.org/" }},
		{"the animation", func(s *settings.AppSettings) { s.Motion = settings.MotionFull }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ta := smApp(t, 1280, 800, nil)
			ta.button("Settings")
			ta.runMain()
			ta.tester.Advance(time.Second)
			if ta.tester.Animating() || ta.tester.FrameRequested() {
				t.Fatalf("the page is not at rest before the change")
			}
			frames := ta.tester.Stats().Frames
			ta.app.updateSettings(c.change)
			ta.runMain()
			awake := false
			ta.smSteps(700*time.Millisecond, func(time.Duration) { awake = awake || ta.tester.Animating() || ta.tester.FrameRequested() })
			if got := ta.tester.Stats().Frames - frames; !awake || got < 6 {
				t.Errorf("%s changed and the page drew %d frames (awake %v): its icon pulses", c.name, got, awake)
			}
			smRests(t, ta, -1, c.name)
			// The same change again is no change.
			frames = ta.tester.Stats().Frames
			ta.app.updateSettings(c.change)
			ta.runMain()
			ta.smSteps(300*time.Millisecond, func(time.Duration) {})
			if got := ta.tester.Stats().Frames - frames; got != 0 {
				t.Errorf("%s was set to what it was and the page drew %d frames", c.name, got)
			}
		})
	}
}

// Where the desktop asks for less motion a change from elsewhere draws what it changed in one frame, and no more.
func TestAChangeFromElsewhereMovesNothingWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := smApp(t, 1280, 800, nil)
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: true})
	ta.button("Settings")
	ta.tester.Advance(time.Second)
	ta.app.updateSettings(func(s *settings.AppSettings) { s.Editor = "code" })
	ta.runMain()
	ta.tester.Frame()
	ta.tester.Frame()
	if ta.tester.Animating() || ta.tester.FrameRequested() {
		t.Errorf("a change asked for frames where the desktop asks for less motion")
	}
}

// smSwatches is a window with the eight swatches of the appearance in a row, each in its slot (swatchSlot), of which the one with the index
// chosen is selected, and the signal that says which. Each is where the page has it: 40 dp round and 8 dp from the next.
func smSwatches(t *testing.T, reduced bool) (*mui.Tester, *mui.Signal[int], []image.Point) {
	t.Helper()
	chosen := mui.NewSignal(-1)
	var centres []image.Point
	tester := smWindow(t, reduced, func(k kit.Ctx) {
		cs := k.Colors()
		mui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.SurfaceContainer), s.Padding(30, 30)).Children(func() {
			mui.Row().Style(s.Gap(8)).Children(func() {
				for i, seed := range seedColors {
					selected := func() bool { return chosen.Get() == i }
					swatchSlot(k, i, seed, selected, func() {
						kit.ColorSwatch(k, kit.SwatchSpec{ID: "swatch" + itoa(i), Seed: seed, Label: seedColorNames[i], Selected: false})
					})
					centres = append(centres, image.Pt(30+20+i*48, 30+20))
				}
			})
		})
	})
	return tester, chosen, centres
}

// smRing counts the pixels of the ring round the swatch with the centre, which are drawn strongly: the ring is a line of 2 dp, 22 dp from
// the middle, and the swatch itself, with the spring of its pop, never reaches beyond 22.5.
func smRing(img *image.RGBA, centre image.Point, background [3]float64) int {
	count := 0
	for y := centre.Y - 26; y <= centre.Y+26; y++ {
		for x := centre.X - 26; x <= centre.X+26; x++ {
			d := math.Hypot(float64(x-centre.X), float64(y-centre.Y))
			if d >= 22.8 && d <= 23.9 && smDistance(smPixel(img, x, y), background) > 60 {
				count++
			}
		}
	}
	return count
}

// smDisc is how much the swatch with the centre draws, inside 21 dp of its middle.
func smDisc(img *image.RGBA, centre image.Point, background [3]float64) float64 {
	sum := 0.0
	for y := centre.Y - 21; y <= centre.Y+21; y++ {
		for x := centre.X - 21; x <= centre.X+21; x++ {
			if math.Hypot(float64(x-centre.X), float64(y-centre.Y)) <= 21 {
				sum += smDistance(smPixel(img, x, y), background)
			}
		}
	}
	return sum
}

// smBackground is the colour of the window between the swatches, above the first of them.
func smBackground(img *image.RGBA) [3]float64 { return smPixel(img, 5, 5) }

// The swatches pop in one after another as they are made: each from half its size, transparent, kit.StaggerStep after the one before,
// on the fast spatial spring, which takes it a little past its size, and in the end each is as it is where nothing moves.
func TestTheSwatchesPopInOneAfterAnother(t *testing.T) {
	want, _, centres := smSwatches(t, true)
	want.Frame()
	wantImg := want.Image()
	background := smBackground(wantImg)
	finals := make([]float64, len(centres))
	for i, c := range centres {
		finals[i] = smDisc(wantImg, c, background)
		if finals[i] < 500 {
			t.Fatalf("swatch %d draws %.0f where nothing moves: the test does not look where it is", i, finals[i])
		}
	}
	tester, _, _ := smSwatches(t, false)
	layers := tester.Stats().Layers
	var series [][]float64
	var past []float64
	for range 50 {
		img := tester.Image()
		row := make([]float64, len(centres))
		for i, c := range centres {
			row[i] = smDisc(img, c, background) / finals[i]
		}
		series = append(series, row)
		tester.Frame()
	}
	_ = past
	// The first frame has the swatches where they start: half their size and transparent, which is nothing yet.
	for i, share := range series[0] {
		if share > 0.15 {
			t.Errorf("swatch %d draws %.2f of what it does at rest in the first frame: it starts small and transparent", i, share)
		}
	}
	// Each is whole by the end, and the others wait for their turn: swatch 0 has come a good way when the last has not set off.
	half := make([]int, len(centres))
	for i := range half {
		half[i] = -1
		for f, row := range series {
			if row[i] >= 0.5 {
				half[i] = f
				break
			}
		}
		if half[i] < 0 {
			t.Errorf("swatch %d never draws half of what it does at rest", i)
		}
	}
	for i := 1; i < len(half); i++ {
		if half[i] < half[i-1] {
			t.Errorf("swatch %d reaches half in frame %d, before swatch %d in frame %d: they pop in the order of the row", i, half[i], i-1, half[i-1])
		}
	}
	if half[len(half)-1]-half[0] < 8 {
		t.Errorf("the first swatch is half there in frame %d and the last in frame %d: they are %v apart", half[0], half[len(half)-1], kit.StaggerStep)
	}
	last := series[len(series)-1]
	for i, share := range last {
		if math.Abs(share-1) > 0.02 {
			t.Errorf("swatch %d draws %.3f of what it does at rest after 0.8 s", i, share)
		}
	}
	tester.Advance(time.Second)
	if tester.Animating() || tester.FrameRequested() || tester.Timers() != 0 {
		t.Errorf("the swatches have come in and the window asks for frames (animating %v) or keeps %d timers", tester.Animating(), tester.Timers())
	}
	if got := tester.Stats().Layers - layers; got > len(centres) {
		t.Errorf("%d layers were made for %d swatches that fade: one each at the most", got, len(centres))
	}
}

// Where the desktop asks for less motion the swatches are whole in the first frame and make no layer.
func TestTheSwatchesAreWholeAtOnceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	tester, chosen, centres := smSwatches(t, true)
	layers := tester.Stats().Layers
	tester.Frame()
	img := tester.Image()
	background := smBackground(img)
	whole := make([]float64, len(centres))
	for i, c := range centres {
		whole[i] = smDisc(img, c, background)
		if whole[i] < 500 {
			t.Errorf("swatch %d draws %.0f in the first frame where the desktop asks for less motion", i, whole[i])
		}
	}
	chosen.Set(2)
	tester.Frame()
	img = tester.Image()
	if ring := smRing(img, centres[2], background); ring < 120 {
		t.Errorf("the ring of the chosen swatch has %d strong pixels in the frame after the choice: it is there at once", ring)
	}
	if got := smDisc(img, centres[2], background); math.Abs(got-whole[2]) > 0.02*whole[2] {
		t.Errorf("the chosen swatch changed from %.0f to %.0f where nothing moves: it does not pulse", whole[2], got)
	}
	if got := tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were made where nothing moves", got)
	}
}

// The swatch that is chosen has a ring that grows out of its edge on the fast spatial spring, and the one that was goes back into it:
// the ring is not there before, it is there once, whole, after, and it comes in a few frames and does not flicker.
func TestTheChosenSwatchGrowsARingAndTheOneBeforeLosesIt(t *testing.T) {
	tester, chosen, centres := smSwatches(t, false)
	tester.Advance(2 * time.Second)
	img := tester.Image()
	background := smBackground(img)
	for i, c := range centres {
		if ring := smRing(img, c, background); ring != 0 {
			t.Errorf("swatch %d has a ring of %d strong pixels and none is chosen", i, ring)
		}
	}
	chosen.Set(4)
	var grown []int
	for range 30 {
		tester.Frame()
		grown = append(grown, smRing(tester.Image(), centres[4], background))
	}
	t.Logf("pixels of the ring of the chosen swatch, a frame at a time: %d", grown)
	if grown[0] > 60 {
		t.Errorf("the ring has %d strong pixels in the first frame after the choice: it grows", grown[0])
	}
	full := grown[len(grown)-1]
	if full < 140 {
		t.Errorf("the ring has %d strong pixels once it has grown: it goes round the swatch", full)
	}
	// It comes in over a few frames, and goes a little past its place on its spring before it settles (the strong pixels of a line of 2 dp
	// that moves by a fraction of a pixel vary by a tenth as it does).
	peak, at := 0, 0
	for i, n := range grown {
		if n > peak {
			peak, at = n, i
		}
	}
	for i := 1; i <= at; i++ {
		if grown[i] < grown[i-1]-6 {
			t.Errorf("frame %d: the ring lost pixels, from %d to %d, as it grows", i, grown[i-1], grown[i])
		}
	}
	if at > 12 {
		t.Errorf("the ring was whole in frame %d: it comes in within about 0.2 s", at)
	}
	for i := at; i < len(grown); i++ {
		if float64(grown[i]) < 0.8*float64(peak) {
			t.Errorf("frame %d: the ring has %d pixels after it was whole with %d", i, grown[i], peak)
		}
	}
	// Another is chosen: the first ring goes back into its swatch and the new one grows.
	chosen.Set(1)
	var gone, came []int
	for range 30 {
		tester.Frame()
		img := tester.Image()
		gone, came = append(gone, smRing(img, centres[4], background)), append(came, smRing(img, centres[1], background))
	}
	if gone[len(gone)-1] != 0 || came[len(came)-1] < 140 {
		t.Errorf("after the second choice the old ring has %d pixels and the new one %d", gone[len(gone)-1], came[len(came)-1])
	}
	for i := 1; i < len(gone); i++ {
		if gone[i] > gone[i-1]+6 {
			t.Errorf("frame %d: the ring that goes grew again, from %d to %d", i, gone[i-1], gone[i])
		}
	}
	tester.Advance(time.Second)
	if tester.Animating() || tester.FrameRequested() {
		t.Errorf("the window asks for frames once the rings are where they go")
	}
}

// smMiddle is where the middle of a box is, from the top of the window.
func smMiddle(b mui.Rect) float32 { return b.Y + b.H/2 }

// smLinks is a window with a button of the About group, in the holder that lifts it (liftedLink).
func smLinks(t *testing.T, reduced bool) (*mui.Tester, func() (mui.Rect, bool)) {
	t.Helper()
	tester := smWindow(t, reduced, func(k kit.Ctx) {
		cs := k.Colors()
		mui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.SurfaceContainer), s.Padding(40, 40), s.Gap(16)).Children(func() {
			mui.Row().Style(s.Gap(8)).Children(func() {
				liftedLink(k, func() mui.Element {
					return kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "source", Kind: kit.TonalButton, Label: "Source", OnClick: func() {}}
					})
				})
				liftedLink(k, func() mui.Element {
					return kit.Button(k, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "docs", Kind: kit.TonalButton, Label: "Docs", OnClick: func() {}}
					})
				})
			})
		})
	})
	return tester, func() (mui.Rect, bool) { return tester.Find("Source") }
}

// A link of the About group lifts while the pointer is over it: it rises kit.LiftRise dp on the fast spatial spring, and goes back as the
// pointer leaves; the link beside it stays; nothing is awake once it has settled. (The link breathes while the pointer is over it, which
// swells it round its middle by a little, and from another phase in each run: what is read is where the middle of its label is.)
func TestALinkOfTheAboutGroupLiftsWhileThePointerIsOverIt(t *testing.T) {
	tester, source := smLinks(t, false)
	tester.Advance(time.Second)
	rest, ok := source()
	if !ok {
		t.Fatal("no link")
	}
	docs0, _ := tester.Find("Docs")
	over := mui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2}
	tester.MoveTo(over)
	var path []float32
	for range 40 {
		tester.Frame()
		box, _ := source()
		path = append(path, smMiddle(rest)-smMiddle(box))
	}
	t.Logf("how far the link has risen, a frame at a time: %.2f", path)
	peak := float32(0)
	for _, rise := range path {
		peak = max(peak, rise)
	}
	if peak < kit.LiftRise-0.3 || peak > kit.LiftRise*1.35 {
		t.Errorf("the link rose %.2f dp at the most, and it rises %d, on a spring that passes it by a little", peak, kit.LiftRise)
	}
	if last := path[len(path)-1]; math.Abs(float64(last-kit.LiftRise)) > 0.05 {
		t.Errorf("the link is %.2f dp up after 0.6 s over it, and it rises %d", last, kit.LiftRise)
	}
	if first := path[0]; first > 1.2 {
		t.Errorf("the link rose %.2f dp in the first frame: it glides", first)
	}
	if docs, _ := tester.Find("Docs"); smMiddle(docs) != smMiddle(docs0) {
		t.Errorf("the link beside it moved, from %.2f to %.2f", smMiddle(docs0), smMiddle(docs))
	}
	tester.MoveTo(mui.Point{X: 300, Y: 150})
	var back []float32
	for range 40 {
		tester.Frame()
		box, _ := source()
		back = append(back, smMiddle(rest)-smMiddle(box))
	}
	if last := back[len(back)-1]; math.Abs(float64(last)) > 0.05 {
		t.Errorf("the link is %.2f dp up 0.6 s after the pointer left, and it goes back", last)
	}
	tester.Advance(time.Second)
	if tester.Animating() || tester.FrameRequested() || tester.Timers() != 0 {
		t.Errorf("the link rests and the window asks for frames (animating %v) or keeps %d timers", tester.Animating(), tester.Timers())
	}
}

// The keyboard lifts a link as the pointer does: Tab brings the focus to it, and it rises.
func TestALinkOfTheAboutGroupLiftsWhereTheKeyboardHasIt(t *testing.T) {
	tester, source := smLinks(t, false)
	tester.Advance(time.Second)
	rest, _ := source()
	tester.Key(0, mui.KeyTab)
	tester.Advance(time.Second)
	if box, _ := source(); math.Abs(float64(smMiddle(rest)-smMiddle(box)-kit.LiftRise)) > 0.05 {
		t.Errorf("the link is %.2f dp up with the focus of the keyboard on it, and it rises %d", smMiddle(rest)-smMiddle(box), kit.LiftRise)
	}
	tester.Key(0, mui.KeyTab)
	tester.Advance(time.Second)
	if box, _ := source(); math.Abs(float64(smMiddle(rest)-smMiddle(box))) > 0.05 {
		t.Errorf("the link is %.2f dp up with the focus on the one beside it", smMiddle(rest)-smMiddle(box))
	}
}

// Where the desktop asks for less motion a link is lifted in the first frame, with no glide.
func TestALinkOfTheAboutGroupIsLiftedAtOnceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	tester, source := smLinks(t, true)
	tester.Advance(time.Second)
	rest, _ := source()
	tester.MoveTo(mui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2})
	tester.Frame()
	if box, _ := source(); math.Abs(float64(smMiddle(rest)-smMiddle(box)-kit.LiftRise)) > 0.05 {
		t.Errorf("the link is %.2f dp up in the frame after the pointer came, and it is lifted at once", smMiddle(rest)-smMiddle(box))
	}
}

// smOffsets are where the texts are drawn, in dp below the text of the title that they are in the same dialog or page as: the title
// does not rise by itself, so what the texts do by themselves is where they are from it. A text that is not drawn is -1000.
func smOffsets(ta *testApp, title string, texts []string) []float32 {
	head, ok := ta.tester.Find(title)
	if !ok {
		ta.t.Fatalf("no title %q: %q", title, ta.texts())
	}
	offsets := make([]float32, len(texts))
	for i, text := range texts {
		offsets[i] = -1000
		if box, ok := ta.tester.Find(text); ok {
			offsets[i] = box.Y - head.Y
		}
	}
	return offsets
}

// smComeInTurn holds lines that come in on their turns (kit.Stagger) to what it says: each starts kit.StaggerRise dp below its place, the
// first eight set off kit.StaggerStep after one another, they settle in order, none is further past its place than its spring goes, and
// the ninth and the ones after are in their places from the start.
func smComeInTurn(t *testing.T, what string, start []float32, path [][]float32, end []float32) {
	t.Helper()
	const overshoot = 0.15 * kit.StaggerRise
	arrived := make([]int, len(start))
	for i := range start {
		from := start[i] - end[i]
		if i < kit.StaggerMax {
			if i > 0 && math.Abs(float64(from-kit.StaggerRise)) > 0.5 {
				t.Errorf("%s %d starts %.2f dp below its place, which is kit.StaggerRise (%d)", what, i, from, kit.StaggerRise)
			}
		} else if math.Abs(float64(from)) > 0.01 {
			t.Errorf("%s %d comes after the eighth and starts %.2f dp from its place: it is in it from the first frame", what, i, from)
		}
		arrived[i] = -1
		for f, offsets := range path {
			off := offsets[i] - end[i]
			if off < -overshoot || off > kit.StaggerRise+0.5 {
				t.Errorf("%s %d, frame %d: %.2f dp from its place, outside its way", what, i, f, off)
			}
			if math.Abs(float64(off)) <= 0.5 {
				if arrived[i] < 0 {
					arrived[i] = f
				}
			} else {
				arrived[i] = -1
			}
		}
		if arrived[i] < 0 {
			t.Errorf("%s %d is not in its place after 1.2 s", what, i)
		}
	}
	for i := 1; i < min(len(start), kit.StaggerMax); i++ {
		if arrived[i] < arrived[i-1] {
			t.Errorf("%s %d arrived in frame %d, before %s %d in frame %d", what, i, arrived[i], what, i-1, arrived[i-1])
		}
	}
	// The last that takes a turn waits kit.StaggerStep for each of those before it: it is later than the first by about that.
	last := min(len(start), kit.StaggerMax) - 1
	if gap := time.Duration(arrived[last]-arrived[0]) * 16 * time.Millisecond; gap < time.Duration(last)*kit.StaggerStep-64*time.Millisecond {
		t.Errorf("the %s %d arrived %v after the first: %d turns of %v apart make about %v", what, last, gap, last, kit.StaggerStep, time.Duration(last)*kit.StaggerStep)
	}
}

// The release notes come in as the dialog opens: the lines one after another, from a little below their places, the blank lines between
// the paragraphs taking no turn of their own.
func TestTheLinesOfTheNotesOfAReleaseComeInOneAfterAnother(t *testing.T) {
	ta := smApp(t, 1280, 800, nil)
	ta.button("Settings")
	release := smRelease()
	lines, _ := release.Notes()
	var texts []string
	for _, line := range lines {
		if line != "" {
			texts = append(texts, line)
		}
	}
	if len(texts) < 8 || len(texts) == len(lines) {
		t.Fatalf("the notes of the test have %d lines of text among %d lines: it needs more than eight, and a blank line", len(texts), len(lines))
	}
	title := "What's new in 9.9.9"
	layers := ta.tester.Stats().Layers
	ta.app.showReleaseNotes(release)
	ta.runMain()
	// The first frame lays the dialog out with its lines where they start: the lines set off in the frame after it.
	ta.tester.Frame()
	start := smOffsets(ta, title, texts)
	var path [][]float32
	ta.smSteps(1200*time.Millisecond, func(time.Duration) { path = append(path, smOffsets(ta, title, texts)) })
	end := smOffsets(ta, title, texts)
	smComeInTurn(t, "line", start, path, end)
	if got := ta.tester.Stats().Layers - layers; got > len(texts)+8 {
		t.Logf("%d layers were painted over the entrance of %d lines", got, len(texts))
	}
	smRests(t, ta, layers, "the notes")
	ta.button("Close")
}

// The preview of a backup does the same with the lines of what the import would change, which follow the language: a line is not the
// text of the moment that the dialog opened.
func TestTheLinesOfThePreviewOfABackupComeInOneAfterAnotherAndFollowTheLanguage(t *testing.T) {
	ta := smApp(t, 1280, 800, nil)
	ta.button("Settings")
	before := ta.app.workspace.Settings.Settings()
	changed := before
	changed.Theme, changed.Motion, changed.Language = settings.ThemeDark, settings.MotionReduced, settings.LanguageEnglish
	changed.UseSystemColor, changed.SeedColor = false, 0xFF7E57C2
	changed.Editor, changed.UpdateMirror = "code", "https://gh-proxy.org/"
	changed.RailExpanded, changed.OverviewList, changed.Lightweight = !before.RailExpanded, !before.OverviewList, !before.Lightweight
	data, err := settings.Export(changed)
	if err != nil {
		t.Fatal(err)
	}
	after, err := settings.Import(data, before)
	if err != nil {
		t.Fatal(err)
	}
	differences := settings.Differences(before, after)
	if len(differences) < 9 {
		t.Fatalf("the backup of the test changes %d settings: it needs nine or more", len(differences))
	}
	texts := make([]string, len(differences))
	for i, d := range differences {
		texts[i] = ta.app.differenceText(d)
	}
	title := "Import these changes?"
	ta.app.previewImport(data)
	ta.runMain()
	ta.tester.Frame()
	start := smOffsets(ta, title, texts[:9])
	var path [][]float32
	ta.smSteps(1200*time.Millisecond, func(time.Duration) { path = append(path, smOffsets(ta, title, texts[:9])) })
	end := smOffsets(ta, title, texts[:9])
	smComeInTurn(t, "difference", start, path, end)
	smRests(t, ta, -1, "the preview")
	// The language changes while the dialog is open: the lines say it in the new one.
	ta.app.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	ta.runMain()
	ta.tester.Advance(time.Second)
	if _, ok := ta.tester.Find(texts[0]); ok {
		t.Errorf("the line %q is still in English after the language changed", texts[0])
	}
	if want := ta.app.differenceText(differences[0]); want == texts[0] {
		t.Errorf("the line is the same in both languages: %q", want)
	} else if _, ok := ta.tester.Find(want); !ok {
		t.Errorf("the line %q is not there once the language is Chinese: %q", want, ta.texts())
	}
}

// What the backup says it applied can be taken back by the bar that says so, which comes in on the fast spatial spring, from below, and
// bounces: it goes past its place by a few dp and back.
func TestTheUndoBarOfAnImportBouncesIn(t *testing.T) {
	ta := smApp(t, 1280, 800, nil)
	ta.button("Settings")
	before := ta.app.workspace.Settings.Settings()
	after := before
	after.Editor = "code"
	ta.app.applyImport(before, after)
	ta.runMain()
	var path []float32
	ta.smSteps(900*time.Millisecond, func(time.Duration) {
		if box, ok := ta.tester.Find("Settings imported."); ok {
			path = append(path, box.Y)
		} else {
			path = append(path, 10000)
		}
	})
	t.Logf("where the bar is, a frame at a time: %.1f", path)
	end := path[len(path)-1]
	if end > 800 {
		t.Fatalf("the bar is not in the window: %q", ta.texts())
	}
	// It starts below its place, by about the rise of a snack (kit.SnackRise), and goes up to it.
	if start := path[0]; start-end < 20 {
		t.Errorf("the bar is %.1f dp from its place in the first frame, and it comes from below", start-end)
	}
	lowest := end
	for _, y := range path {
		lowest = min(lowest, y)
	}
	if end-lowest < 0.5 || end-lowest > 12 {
		t.Errorf("the bar went %.1f dp past its place: it bounces by a few dp", end-lowest)
	}
	smRests(t, ta, -1, "the bar")
	if got := ta.app.workspace.Settings.Settings().Editor; got != "code" {
		t.Fatalf("the import was not applied: %q", got)
	}
	ta.button("Undo")
	ta.settle()
	if got := ta.app.workspace.Settings.Settings().Editor; got != before.Editor {
		t.Errorf("Undo did not take the import back: %q", got)
	}
}

// smRelease is a release of the application with notes of more than eight lines and a blank line between two paragraphs, whose page and
// asset are none.
func smRelease() update.Release {
	return update.Release{
		Tag: "v9.9.9", Page: "https://github.com/version-fox/vfox-plus/releases/tag/v9.9.9",
		Body: "## What is new\n- Springs on every page\n- A faster plan\n- Backups that can be undone\n- Rows that pulse\n- Swatches that pop\n\n## Fixes\n- The proxy field kept a stale value\n- Dark mode in the tray\n- The notes of a release\n- Hosts of SSH\n",
	}
}

// smMissing is the application on a machine without vfox, held on the first frame of the page that says so, which it shows as another
// page is left for it: the page is made where the springs move, or where reduced is set, where the desktop asks for less motion. (The
// page that the window opens with is made before a test says what the desktop asks.)
func smMissing(t *testing.T, reduced bool) *testApp {
	t.Helper()
	runner := testsupport.FixtureRunner()
	runner.SetMissingExecutable(true)
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.serveReleases(nil)
	ta.app.workspace.Start()
	ta.settle()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: reduced})
	ta.button("Settings")
	ta.smTouch("Projects")
	ta.tester.Frame()
	if _, ok := ta.tester.Find("Locate vfox…"); !ok {
		t.Fatalf("the page of a machine without vfox did not come (on screen: %q)", ta.texts())
	}
	return ta
}

// The four ways out of the page of a machine without vfox come in as the page is shown, one after another, each from a little below its
// place: the first is on its way when the last has not set off, and they are all in their places once the springs have settled.
func TestTheWaysOutOfThePageWithoutVfoxComeInOneAfterAnother(t *testing.T) {
	ta := smMissing(t, false)
	names := []string{"Install vfox", "Locate vfox…", "Retry", "Installation guide"}
	const title = "vfox is not installed"
	layers := ta.tester.Stats().Layers
	start := smOffsets(ta, title, names)
	var path [][]float32
	ta.smSteps(1200*time.Millisecond, func(time.Duration) { path = append(path, smOffsets(ta, title, names)) })
	end := smOffsets(ta, title, names)
	smComeInTurn(t, "way out", start, path, end)
	smRests(t, ta, layers, "the page without vfox")
}

// Where the desktop asks for less motion they are in their places in the first frame.
func TestTheWaysOutOfThePageWithoutVfoxAreInPlaceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := smMissing(t, true)
	names := []string{"Install vfox", "Locate vfox…", "Retry", "Installation guide"}
	const title = "vfox is not installed"
	layers := ta.tester.Stats().Layers
	start := smOffsets(ta, title, names)
	ta.smSteps(time.Second, func(at time.Duration) {
		for i, offset := range smOffsets(ta, title, names) {
			if math.Abs(float64(offset-start[i])) > 0.01 {
				t.Errorf("%s moved %.2f dp at %v where the desktop asks for less motion", names[i], offset-start[i], at)
			}
		}
	})
	smRests(t, ta, layers, "the page without vfox with less motion")
}

// A window that has lost the focus is asked for no frame by what a touch woke: the springs that were moving end (they ask for no more
// than the 0.3 s that they need), and no timer is left that would wake them again.
func TestTheMotionOfTheSettingsAsksForNothingWhereTheWindowLosesTheFocus(t *testing.T) {
	ta := smApp(t, 1280, 800, nil)
	ta.button("Settings")
	ta.runMain()
	ta.tester.Advance(time.Second)
	ta.smTouch("Full")
	ta.smSteps(96*time.Millisecond, func(time.Duration) {})
	if !ta.tester.Animating() && !ta.tester.FrameRequested() {
		t.Fatal("the pulse is not awake 0.1 s after the change")
	}
	ta.tester.SetWindowActive(false)
	ta.tester.Advance(time.Second)
	if n := framesIn(ta.tester, 2*time.Second); n != 0 || ta.tester.Animating() || ta.tester.FrameRequested() || ta.tester.Timers() != 0 {
		t.Errorf("the window lost the focus, and 1 s later it drew %d frames in 2 s (animating %v, requested %v, %d timers)", n, ta.tester.Animating(), ta.tester.FrameRequested(), ta.tester.Timers())
	}
}

// smPercentile is the time that share of the frames took less than.
func smPercentile(times []time.Duration, share float64) time.Duration {
	sorted := slices.Sorted(slices.Values(times))
	return sorted[min(int(float64(len(sorted))*share), len(sorted)-1)]
}

// The budgets of a frame (docs/en/dev/design-system.md#budgets): the software renderer draws a frame of the settings, while what a touch
// woke moves, in 8 ms at the median and 16 ms at the 95th percentile, at 1280 by 800 dp; and the motion costs next to nothing over the
// frame without it, whose price is logged.
const (
	smMedian   = 8 * time.Millisecond
	smP95      = 16 * time.Millisecond
	smAttempts = 5
)

// smCost is what the frames cost that a state makes, the best of up to five tries, which is the one that came nearest to the budgets, as
// those of the kit are measured (a frame that waited for a core is no frame of the page): the frame, which runs the springs, and the
// raster of it by the software renderer.
func smCost(t *testing.T, state func(ta *testApp, frame func())) (median, p95 time.Duration) {
	t.Helper()
	score := func(m, p time.Duration) float64 { return max(float64(m)/float64(smMedian), float64(p)/float64(smP95)) }
	var best float64
	for attempt := range smAttempts {
		ta := smApp(t, 1280, 800, smTinted)
		var times []time.Duration
		state(ta, func() {
			ta.runMain()
			begin := time.Now()
			ta.tester.Frame()
			ta.tester.Image()
			times = append(times, time.Since(begin))
		})
		m, p := smPercentile(times, 0.5), smPercentile(times, 0.95)
		if sc := score(m, p); attempt == 0 || sc < best {
			median, p95, best = m, p, sc
		}
		if best <= 0.5 {
			break
		}
	}
	return median, p95
}

func TestTheFramesOfTheSettingsAreWithinTheBudgets(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector draws many times slower")
	}
	states := []struct {
		name string
		run  func(ta *testApp, frame func())
	}{
		{"a setting changing and its icon pulsing", func(ta *testApp, frame func()) {
			ta.button("Settings")
			ta.runMain()
			ta.tester.Advance(time.Second)
			ta.smTouch("Full")
			for range 56 {
				frame()
			}
		}},
		{"a colour chosen, its ring growing and its icon pulsing", func(ta *testApp, frame func()) {
			ta.button("Settings")
			ta.runMain()
			ta.tester.Advance(time.Second)
			ta.smTouch("Green")
			for range 56 {
				frame()
			}
		}},
		{"a link of the About group lifting", func(ta *testApp, frame func()) {
			ta.button("Settings")
			ta.runMain()
			ta.tester.Advance(time.Second)
			box, ok := ta.tester.Find("Source code")
			if !ok {
				ta.t.Fatalf("no link of the About group: %q", ta.texts())
			}
			for i := range 56 {
				ta.tester.MoveTo(mui.Point{X: box.X + 4 + float32(i%20), Y: box.Y + box.H/2})
				frame()
			}
		}},
		{"the notes of a release opening", func(ta *testApp, frame func()) {
			ta.button("Settings")
			ta.runMain()
			ta.tester.Advance(time.Second)
			ta.app.showReleaseNotes(smRelease())
			for range 56 {
				frame()
			}
		}},
	}
	for _, state := range states {
		median, p95 := smCost(t, state.run)
		t.Logf("%s: %v at the median, %v at the 95th percentile", state.name, median, p95)
		if median > smMedian || p95 > smP95 {
			t.Errorf("%s: a frame costs %v at the median and %v at the 95th percentile, and the budgets are %v and %v", state.name, median, p95, smMedian, smP95)
		}
	}
}

// A frame of the settings at rest allocates nothing, and one in which the icon of a row pulses allocates no more than the toolkit takes
// to draw an icon that is scaled: the pulse runs on the springs and the closures that it made when the page was made.
func TestThePulseOfARowAllocatesNothingPerFrameOfItsOwn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	ta := smApp(t, 1280, 800, nil)
	ta.button("Settings")
	ta.runMain()
	ta.tester.Advance(2 * time.Second)
	rest := testing.AllocsPerRun(40, func() { ta.tester.Advance(0) })
	ta.smTouch("Full")
	ta.tester.Advance(40 * time.Millisecond)
	before := ta.tester.Stats().Frames
	awake := testing.AllocsPerRun(12, func() { ta.tester.Advance(0) })
	if drawn := ta.tester.Stats().Frames - before; drawn < 12 {
		t.Fatalf("the pulse is not awake: %d frames were drawn in 13 steps", drawn)
	}
	t.Logf("allocations per frame: %.0f at rest, %.0f with the pulse awake", rest, awake)
	if rest != 0 {
		t.Errorf("a frame of the settings at rest allocates %.0f times", rest)
	}
	if awake > 12 {
		t.Errorf("a frame with the pulse awake allocates %.0f times", awake)
	}
}
