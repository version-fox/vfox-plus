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

// The page that says that vfox cannot be used (unavailablePage) is a kit.StatusMessage, which brings its parts in one after another as it
// is made: the title, the body where it has one, and each way out, each on a turn of its own, StaggerStep after the part before it
// and StaggerRise dp from below (docs/en/dev/design-system.md#the-primitives-of-motion). The page adds nothing to it: a rise of its own
// on a way out would stack on the message's (twice the way from below, and a fade that is drawn in a layer). These tests follow the
// frames, 16 ms each, and hold the ways out to what the message says of them.
//
// The page slides in as a whole as the shell shows it (kit.SwitchView), which moves every part of it alike, so that nothing on it stands
// still to measure from: the parts are measured from one another, which the slide does not change, and from where they come to rest.

import (
	"math"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// smWaysOut are the ways out of the page, in the order of the page: they are the actions of the message, one turn each.
var smWaysOut = []string{"Install vfox", "Locate vfox…", "Retry", "Installation guide"}

// smUnavailable is the application on a machine without vfox, or where it does not respond (broken), held on the first frame of the
// page that says so, which it shows as another page is left for it: the page is made where the springs move, or where reduced is set,
// where the desktop asks for less motion. (The page that the window opens with is made before a test says what the desktop asks.)
func smUnavailable(t *testing.T, reduced, broken bool) *testApp {
	t.Helper()
	runner := testsupport.FixtureRunner()
	if broken {
		runner.On("--version", core.ProcessOutput{Stdout: "hello"})
	} else {
		runner.SetMissingExecutable(true)
	}
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.serveReleases(nil)
	ta.app.workspace.Start()
	ta.until("vfox to be unusable", func() bool {
		availability := ta.app.model().Vfox.Availability()
		return availability == state.VfoxNotFound || availability == state.VfoxBroken
	})
	ta.settle()
	ta.tester.SetPreferences(mui.Preferences{TextScale: 1, ReduceMotion: reduced})
	ta.button("Settings")
	ta.smTouch("Projects")
	ta.tester.Frame()
	if _, ok := ta.tester.Find("Locate vfox…"); !ok {
		t.Fatalf("the page of a machine whose vfox cannot be used did not come (on screen: %q)", ta.texts())
	}
	return ta
}

// smParts are the parts of the message in the order of their turns, from the title: the body, where the message has one, and the ways out.
func smParts(t *testing.T, ta *testApp, broken bool) []string {
	t.Helper()
	if !broken {
		return append([]string{"vfox is not installed"}, smWaysOut...)
	}
	parts := []string{"vfox does not respond"}
	for _, text := range ta.texts() {
		if strings.HasPrefix(text, "The executable ") {
			parts = append(parts, text)
		}
	}
	if len(parts) != 2 {
		t.Fatalf("the message of a vfox that does not respond has no body (on screen: %q)", ta.texts())
	}
	return append(parts, smWaysOut...)
}

// smShown are where the texts are drawn, in dp from the top of the window; a text that is not drawn is -1000.
func smShown(ta *testApp, texts []string) []float32 {
	ys := make([]float32, len(texts))
	for i, text := range texts {
		ys[i] = -1000
		if box, ok := ta.tester.Find(text); ok {
			ys[i] = box.Y
		}
	}
	return ys
}

// smComeInPairs holds the parts of a message, which come in on consecutive turns, to what the message says: each starts at least
// kit.StaggerRise dp below its place, and level with the part before it, so that the rise of the message is the only one (a rise that
// the page stacks on it would leave the ways out further below their places than the title); the part before sets off first and the
// next kit.StaggerStep after it, a frame or two apart; none is further apart from the part before it than the rise, or ahead of it by
// more than its spring goes past its place; and they settle in order, all of them in their places. The slide of the page is the same for
// every part, so that it is not in what is held: it is that of a part from the part before it.
func smComeInPairs(t *testing.T, names []string, start []float32, path [][]float32, end []float32) (setOff []int) {
	t.Helper()
	const overshoot = 0.15 * kit.StaggerRise
	frames := append([][]float32{start}, path...)
	off := func(f, i int) float32 { return frames[f][i] - end[i] }
	arrived := make([]int, len(names))
	for i, name := range names {
		if first := off(0, i); first < kit.StaggerRise-0.5 {
			t.Errorf("%q starts %.2f dp below its place, where it should come from kit.StaggerRise (%d) below it at the least", name, first, kit.StaggerRise)
		}
		arrived[i] = -1
		for f := range frames {
			if math.Abs(float64(off(f, i))) <= 0.5 {
				if arrived[i] < 0 {
					arrived[i] = f
				}
			} else {
				arrived[i] = -1
			}
		}
		if arrived[i] < 0 {
			t.Errorf("%q is not in its place after %v: it is %.2f dp from it", name, time.Duration(len(path))*16*time.Millisecond, off(len(frames)-1, i))
		}
	}
	for i := 1; i < len(names); i++ {
		apart := func(f int) float32 { return off(f, i) - off(f, i-1) }
		if level := apart(0); math.Abs(float64(level)) > 0.5 {
			t.Errorf("%q starts %.2f dp from level with %q: the rise of the page is stacked on that of the message", names[i], level, names[i-1])
		}
		setOff = append(setOff, -1)
		for f := range frames {
			if got := apart(f); got < -overshoot-0.1 || got > kit.StaggerRise {
				t.Errorf("%q, frame %d: %.2f dp from level with %q, outside what the spring of one and the delay of the other allow (%.2f to %d)",
					names[i], f, got, names[i-1], -overshoot, kit.StaggerRise)
			}
			if setOff[i-1] < 0 && apart(f) > 0.25 {
				setOff[i-1] = f
			}
		}
		if setOff[i-1] < 0 {
			t.Errorf("%q never set off before %q", names[i-1], names[i])
		}
		if i > 1 && arrived[i] >= 0 && arrived[i-1] > arrived[i] {
			t.Errorf("%q arrived in frame %d, before %q in frame %d", names[i], arrived[i], names[i-1], arrived[i-1])
		}
	}
	// The part that sets off after one is about StaggerStep, 30 ms, after it: one frame to three.
	for k := 1; k < len(setOff); k++ {
		if setOff[k-1] < 0 || setOff[k] < 0 {
			continue
		}
		if gap := setOff[k] - setOff[k-1]; gap < 1 || gap > 3 {
			t.Errorf("%q set off %d frames after %q, where the turns are %v apart (16 ms a frame)", names[k], gap, names[k-1], kit.StaggerStep)
		}
	}
	t.Logf("the frame in which each part is in its place for good: %v", arrived)
	return setOff
}

// smComeIn follows the page, whose parts are in names, through 1.2 s of frames and holds it to smComeInPairs, to no layer, and to rest
// after it.
func smComeIn(t *testing.T, ta *testApp, names []string) {
	t.Helper()
	layers := ta.tester.Stats().Layers
	start := smShown(ta, names)
	var path [][]float32
	ta.smSteps(1200*time.Millisecond, func(time.Duration) { path = append(path, smShown(ta, names)) })
	end := smShown(ta, names)
	setOff := smComeInPairs(t, names, start, path, end)
	t.Logf("the first frame in which each part set off, from the title: %v (the part after the last of them is not measured: it is the last)", setOff)
	if got := ta.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were painted as the page came in: the rise of a part is a pose, which draws none", got)
	}
	smRests(t, ta, -1, "the page whose vfox cannot be used")
	if n := ta.tester.Timers(); n != 0 {
		t.Errorf("%d timers are left at rest", n)
	}
}

// smInPlace holds the page, where the desktop asks for less motion, to be in its places in the first frame: nothing moves in the first
// second, nor does a layer come, and the window rests.
func smInPlace(t *testing.T, ta *testApp, names []string) {
	t.Helper()
	layers := ta.tester.Stats().Layers
	start := smShown(ta, names)
	ta.smSteps(time.Second, func(at time.Duration) {
		for i, y := range smShown(ta, names) {
			if math.Abs(float64(y-start[i])) > 0.01 {
				t.Errorf("%q moved %.2f dp at %v where the desktop asks for less motion", names[i], y-start[i], at)
			}
		}
	})
	if got := ta.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were painted where nothing moves", got)
	}
	smRests(t, ta, -1, "the page whose vfox cannot be used, with less motion")
}

// The four ways out of the page of a machine without vfox come in as the page is shown, one after another, each from a little below its
// place: the title is first, and each way a turn after the one before it, and they are all in their places once the springs have settled.
func TestTheWaysOutOfThePageWithoutVfoxComeInOneAfterAnother(t *testing.T) {
	ta := smUnavailable(t, false, false)
	smComeIn(t, ta, smParts(t, ta, false))
}

// Where the desktop asks for less motion they are in their places in the first frame.
func TestTheWaysOutOfThePageWithoutVfoxAreInPlaceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := smUnavailable(t, true, false)
	smInPlace(t, ta, smParts(t, ta, false))
}

// Where vfox does not respond the message has a body, which takes the turn after the title, so that the ways out come on the turns after
// it, a turn later than they do where vfox is not found.
func TestTheWaysOutOfThePageWhereVfoxDoesNotRespondComeInAfterItsBodyOneAfterAnother(t *testing.T) {
	ta := smUnavailable(t, false, true)
	smComeIn(t, ta, smParts(t, ta, true))
}

// Where the desktop asks for less motion, the body and the ways out of the page where vfox does not respond are in their places in the
// first frame.
func TestTheWaysOutOfThePageWhereVfoxDoesNotRespondAreInPlaceWhereTheDesktopAsksForLessMotion(t *testing.T) {
	ta := smUnavailable(t, true, true)
	smInPlace(t, ta, smParts(t, ta, true))
}
