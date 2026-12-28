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

package chrome

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrometest"
)

// A series that a spring made is eased: it began far from its end, was seen between its places in several frames, and did not go back;
// one that took its place at once was seen between in none, which is the way of a page that moves nothing.
func TestAWayIsEasedWhereASpringTookTheNumberToItsEnd(t *testing.T) {
	spring := Series{40, 31.2, 22.9, 16, 10.4, 6, 2.7, 0.6, -0.3, -0.4, -0.2, 0, 0}
	way := spring.Way(0.5)
	if way.From != 40 || way.To != 0 || way.Frames != 13 || way.Between != 7 || way.Back != 0 || way.Past != 0.4 {
		t.Errorf("a spring that overshoots went %+v", way)
	}
	if err := way.Eased(20, 3, 1); err != nil {
		t.Errorf("a spring that took 40 to 0 in 13 frames is not eased: %v", err)
	}
	if err := way.Jumped(); err == nil || !strings.Contains(err.Error(), "in 7 of 13 frames") {
		t.Errorf("a spring that was seen on its way took its place at once: %v", err)
	}

	jump := Series{40, 40, 0, 0, 0}
	if err := jump.Way(0.5).Jumped(); err != nil {
		t.Errorf("a number that went from 40 to 0 between two frames did not jump: %v", err)
	}
	if err := jump.Way(0.5).Eased(20, 3, 1); err == nil || !strings.Contains(err.Error(), "between its places in 0 of 5 frames") {
		t.Errorf("a jump was eased: %v", err)
	}
	// A way that goes the other way is the same way.
	if err := (Series{0, 10, 25, 35, 39, 40, 40}).Way(0.5).Eased(20, 3, 1); err != nil {
		t.Errorf("a number that went up, from 0 to 40, is not eased: %v", err)
	}
	// What a spring does after it came to its end, going back to rest from its overshoot, is not a stutter on the way.
	overshoot := Series{40, 28, 14, 4, -2, -1.2, -0.4, 0, 0}.Way(0.5)
	if overshoot.Back != 0 || overshoot.Past != 2 {
		t.Errorf("a spring that went 2 past its end and came back to it went %+v", overshoot)
	}
	if err := overshoot.Eased(20, 3, 3); err != nil {
		t.Errorf("a spring that overshoots by 2 is not eased: %v", err)
	}

	for name, c := range map[string]struct {
		series Series
		want   string
	}{
		"a number that goes back":         {Series{40, 20, 25, 10, 0, 0}, "went back in 1 frames"},
		"a number that goes past":         {Series{40, 30, 20, 10, 5, -9, 0, 0}, "went 9.0 past its end"},
		"a number that goes nowhere":      {Series{40, 39.8, 40, 40}, "began 0.0 from its end"},
		"a number that was never seen":    {nil, "the element was in no frame"},
		"a number seen in too few frames": {Series{40, 18, 0}, "between its places in 1 of 3 frames"},
	} {
		if err := c.series.Way(0.5).Eased(20, 3, 1); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// The trace of a series is what moved in it: its first number, each that differs from the one before it, and its last.
func TestTheTraceOfASeriesIsWhatMovedInIt(t *testing.T) {
	series := Series{40, 40, 40, 31.2, 22.9, 16, 16, 10.4, 0.2, 0, 0, 0}
	if got := series.Trace(0.5); !slices.Equal(got, Series{40, 31.2, 22.9, 16, 10.4, 0.2, 0}) {
		t.Errorf("the trace of %v is %v", series, got)
	}
	if got := (Series{5}).Trace(0.5); !slices.Equal(got, Series{5}) {
		t.Errorf("the trace of one number is %v", got)
	}
	if got := Series(nil).Trace(0.5); len(got) != 0 {
		t.Errorf("the trace of no number is %v", got)
	}
}

// The recording follows the element that a selector picked last, and says which animations ran on it.
func TestARecordingFollowsTheElementThatTheSelectorPickedLast(t *testing.T) {
	const sel = ".step"
	recording := Recording{
		{At: 0, Boxes: map[string]Box{sel: {Element: 1, Left: 4, Opacity: 1}}},
		{At: 16, Boxes: map[string]Box{sel: {Element: 1, Left: 4, Opacity: 1}}},
		{At: 32, Boxes: map[string]Box{sel: {Element: 2, Left: 44, Opacity: 0, Running: []string{"vtFromEnd", "fadeIn"}}}},
		{At: 48, Boxes: map[string]Box{sel: {Element: 2, Left: 20, Opacity: 0.6, Running: []string{"fadeIn", "vtFromEnd"}}}},
		{At: 64, Boxes: map[string]Box{sel: {Element: 2, Left: 4, Opacity: 1}}},
		{At: 80, Boxes: map[string]Box{}},
	}
	if got := recording.Of(sel, Left); !slices.Equal(got, Series{44, 20, 4}) {
		t.Errorf("the left of the element that came last, from the frame that had it: %v", got)
	}
	if got := recording.Of(sel, Opacity); !slices.Equal(got, Series{0, 0.6, 1}) {
		t.Errorf("the opacity of the element that came last: %v", got)
	}
	if got := recording.Ran(sel); !slices.Equal(got, []string{"fadeIn", "vtFromEnd"}) {
		t.Errorf("the animations that ran on it: %v", got)
	}
	if got := recording.Of(".never", Left); got != nil {
		t.Errorf("a selector that picked nothing has the series %v", got)
	}
}

// show says in the log of a verbose run how the number went in the frames, so that what a passing check saw can be read.
func show(t *testing.T, what string, series Series, tolerance float64) {
	t.Helper()
	t.Logf("%s: %+v in %d frames", what, series.Way(tolerance), len(series))
}

// A page is at rest where it runs no more animations in the last frame than it ran in the first.
func TestAPageIsAtRestWhereItRunsNoMoreAnimationsThanItDidBefore(t *testing.T) {
	frames := func(active ...int) Recording {
		var recording Recording
		for i, count := range active {
			recording = append(recording, Frame{At: float64(i) * 16, Active: count})
		}
		return recording
	}
	if err := frames(1, 3, 3, 1).Idle(); err != nil {
		t.Errorf("a page that ran what it ran before after its springs ended is not at rest: %v", err)
	}
	if err := frames(0, 2, 2, 0).Idle(); err != nil {
		t.Errorf("a page that ran nothing after its springs ended is not at rest: %v", err)
	}
	if err := frames(0, 2, 2, 1).Idle(); err == nil || !strings.Contains(err.Error(), "still runs 1 animations in its last frame, where it ran 0 in its first") {
		t.Errorf("a page that went on running an animation was at rest: %v", err)
	}
	if err := (Recording{}).Idle(); err == nil {
		t.Error("a page that drew no frame was at rest")
	}
}

// serve opens a page of the handler in the Chrome of the tests, or ends the test on a machine without one (chrometest.Require).
func serve(t *testing.T, handler http.Handler) (tab context.Context, base string) {
	t.Helper()
	binary := chrometest.Require(t, Find)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	allocator, stopAllocator := chromedp.NewExecAllocator(ctx, Options(binary, 800, 600, WithoutSandbox())...)
	t.Cleanup(stopAllocator)
	tab, closeTab := chromedp.NewContext(allocator)
	t.Cleanup(closeTab)
	t.Cleanup(func() { Close(tab) })
	return tab, server.URL
}

// page serves one page of HTML.
func page(content string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, content)
	})
}

// How long a page is watched, in frames and not in time: a computer that is busy draws fewer of them in a second and a spring of the same
// time is seen in fewer, and what the checks need is that the frames came which they read a part in. The time that a spring takes is its own.
const (
	// framesAsItStands are the frames that the page is watched in before the action, in which the elements stand as they stood: the
	// first of them says what the page runs at rest (Recording.Idle), and a part that the action moves is seen to begin in them.
	framesAsItStands = 5
	// framesAfterTheAction are the frames that it is watched in after the action at the least, whatever it ran: a page that moves nothing
	// is seen for as many as one that moves, and a spring that the action starts is in the frames that follow it, within one or two.
	framesAfterTheAction = 12
	// framesAtRest are the frames at the end, in a row, in which the page runs no more animations than it did in the first.
	framesAtRest = 6
	// runningScript says how many animations run on the page now, whatever they run on, as the recorder reads them in each of its frames.
	runningScript = `document.getAnimations().filter((one) => one.playState === "running").length`
)

// atRest waits, for within at the most, for the springs that an action started to come to rest: for the page to have drawn
// framesAfterTheAction frames since the action (acted is what the recorder had read when it ran), and to have run no more animations than
// it did in its first in each of the last framesAtRest. A spring ends in the time that the style sheet gave it, which is no time that the
// test knows, and the page is not at rest before it does.
func atRest(recorder *Recorder, acted watched, within time.Duration) error {
	return waited(within, "the springs to come to rest", func() (bool, string) {
		seen, err := recorder.peek()
		if err != nil {
			return false, err.Error()
		}
		since := seen.Frames - acted.Frames
		return since >= framesAfterTheAction && seen.Calm >= framesAtRest,
			fmt.Sprintf("the page drew %d frames since the action, want %d, and ran no more animations than at first in the last %d, want %d",
				since, framesAfterTheAction, seen.Calm, framesAtRest)
	})
}

// act runs the statements in the page, which the recorder watches, and waits for the springs that they start to come to rest.
func act(t *testing.T, tab context.Context, recorder *Recorder, statements string) {
	t.Helper()
	if _, err := chromedp.Run(tab, chromedp.Evaluate[chromedp.Void]("(() => {"+statements+"})()")); err != nil {
		t.Fatal(err)
	}
	// What was read after the statements ran is what the frames since are counted from: a frame or two that the page drew between the
	// two are not counted, which is a wait for a few frames more than asked and never for fewer.
	acted, err := recorder.peek()
	if err != nil {
		t.Fatal(err)
	}
	if err := atRest(recorder, acted, browserWait); err != nil {
		t.Fatal(err)
	}
}

// watch starts the recorder on the selectors, runs what the page is to do, and returns what the page drew meanwhile.
func watch(t *testing.T, tab context.Context, statements string, selectors ...string) Recording {
	t.Helper()
	// The page is at rest where the watching begins, so that what is seen moving is what the action moved: a part that was still coming
	// in from the action before would be taken for one that this one moves.
	waitFor(t, browserWait, "the page to be at rest before the action", func() (bool, string) {
		running, err := chromedp.Run(tab, chromedp.Evaluate[int](runningScript))
		if err != nil {
			return false, err.Error()
		}
		return running == 0, fmt.Sprintf("%d animations run", running)
	})
	recorder, err := Record(tab, selectors...)
	if err != nil {
		t.Fatal(err)
	}
	// Frames before the action: the elements as they stand.
	waitFor(t, browserWait, fmt.Sprintf("the page to draw %d frames before the action", framesAsItStands), func() (bool, string) {
		seen, err := recorder.peek()
		if err != nil {
			return false, err.Error()
		}
		return seen.Frames >= framesAsItStands, fmt.Sprintf("it drew %d", seen.Frames)
	})
	act(t, tab, recorder, statements)
	recording, err := recorder.Stop()
	if err != nil {
		t.Fatal(err)
	}
	return recording
}

// The springs of an action are waited for until the page is at rest, whatever time they take, and for no longer than they are given
// where the page never is: a spring of 600 ms is not at rest before it ends, a page that moves nothing is at rest as the frames that
// are asked of it have come, and one that goes on moving fails the wait with what it did.
func TestTheSpringsOfAnActionAreWaitedForUntilThePageIsAtRestAndNoLongerThanTheyAreGiven(t *testing.T) {
	tab, base := serve(t, page(`<!doctype html><title>springs</title><link rel="icon" href="data:,">
<style>
  @keyframes grow { from { width: 10px; } to { width: 100px; } }
  .runs { animation: grow 600ms linear; }
  .goes-on { animation: grow 300ms linear infinite alternate; }
</style>
<div id="box" style="height: 10px"></div>`))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	recorder, err := Record(tab, "#box")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, browserWait, "the page to draw the frames before the action", func() (bool, string) {
		seen, err := recorder.peek()
		if err != nil {
			return false, err.Error()
		}
		return seen.Frames >= framesAsItStands, fmt.Sprintf("it drew %d", seen.Frames)
	})
	// try runs the statements, waits for the springs for within at the most, and says how long that took and how many frames the page drew
	// from the action to the end of the wait.
	try := func(statements string, within time.Duration) (took time.Duration, frames int, err error) {
		t.Helper()
		began := time.Now()
		if _, err := chromedp.Run(tab, chromedp.Evaluate[chromedp.Void]("(() => {"+statements+"})()")); err != nil {
			t.Fatal(err)
		}
		acted, err := recorder.peek()
		if err != nil {
			t.Fatal(err)
		}
		err = atRest(recorder, acted, within)
		took = time.Since(began)
		ended, readErr := recorder.peek()
		if readErr != nil {
			t.Fatal(readErr)
		}
		return took, ended.Frames - acted.Frames, err
	}

	// A page that moves nothing is at rest once it has drawn the frames that are asked of it after the action.
	if _, frames, err := try(`document.getElementById("box").dataset.nothing = "moves"`, browserWait); err != nil || frames < framesAfterTheAction {
		t.Errorf("a page that moves nothing was at rest after %d frames, want %d: %v", frames, framesAfterTheAction, err)
	}
	// A spring of 600 ms is not at rest before it ends, and is when it has: it took the time that the style sheet gave it, and no animation runs.
	took, _, err := try(`document.getElementById("box").className = "runs"`, browserWait)
	if err != nil {
		t.Errorf("a spring of 600 ms was never at rest: %v", err)
	}
	if took < 500*time.Millisecond {
		t.Errorf("a spring of 600 ms was at rest after %v, before it ended", took)
	}
	if running, err := chromedp.Run(tab, chromedp.Evaluate[int](runningScript)); err != nil || running != 0 {
		t.Errorf("the page that was at rest runs %d animations: %v", running, err)
	}
	// One that never ends is waited for as long as it was given and no longer, and the failure says what it did.
	began := time.Now()
	_, _, err = try(`document.getElementById("box").className = "goes-on"`, 700*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "the springs to come to rest did not come within 700ms") ||
		!strings.Contains(err.Error(), "ran no more animations than at first in the last 0, want 6") {
		t.Errorf("a spring that never ends was waited for with the result %v", err)
	}
	if lasted := time.Since(began); lasted < 700*time.Millisecond || lasted > 10*time.Second {
		t.Errorf("a spring that never ends was waited for for %v, where it was given 700ms", lasted)
	}
}

const slidePage = `<!doctype html><title>slide</title><link rel="icon" href="data:,">
<style>
  @keyframes slide { from { transform: translateX(40px); } to { transform: none; } }
  @keyframes appear { from { opacity: 0; } }
  .moves { animation: slide 400ms ease-out, appear 400ms ease-out; }
  @media (prefers-reduced-motion: reduce) { * { animation-duration: .01ms !important; } }
</style>
<div id="box"><div class="step">before</div></div>`

// The recorder sees a part slide in a frame at a time, with the animation that did it, and sees the same part in its place at once where
// the browser asks for less motion: the number of frames that saw it between its places is what tells the two apart.
func TestTheRecorderSeesAPartSlideInFrameByFrameAndInPlaceAtOnceWhereTheBrowserAsksForLess(t *testing.T) {
	tab, base := serve(t, page(slidePage))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	const replace = `const next = document.createElement("div"); next.className = "step moves"; next.textContent = "after"; document.getElementById("box").replaceChildren(next);`
	recording := watch(t, tab, replace, ".step")
	show(t, "the part that slides in, its left", recording.Of(".step", Left), 0.5)
	if err := recording.Of(".step", Left).Way(0.5).Eased(20, 4, 3); err != nil {
		t.Errorf("the part that slides in: %v (left: %.1f)", err, recording.Of(".step", Left))
	}
	if err := recording.Of(".step", Opacity).Way(0.02).Eased(0.5, 2, 0.05); err != nil {
		t.Errorf("the part that fades in: %v", err)
	}
	if got := recording.Ran(".step"); !slices.Equal(got, []string{"appear", "slide"}) {
		t.Errorf("the animations that ran on the part: %v, want appear and slide", got)
	}
	if err := recording.Idle(); err != nil {
		t.Errorf("the page after its part slid in: %v", err)
	}
	if mostly := slices.MaxFunc(recording, func(a, b Frame) int { return a.Active - b.Active }); mostly.Active < 2 {
		t.Errorf("the frames saw at most %d animations run while the part slid in, want its two", mostly.Active)
	}

	if err := Emulate(tab, "light", true); err != nil {
		t.Fatal(err)
	}
	reduced := watch(t, tab, replace, ".step")
	show(t, "the same part where the browser asks for less motion, its left", reduced.Of(".step", Left), 0.5)
	if err := reduced.Of(".step", Left).Way(0.5).Jumped(); err != nil {
		t.Errorf("the part that comes where the browser asks for less motion: %v (left: %.1f)", err, reduced.Of(".step", Left))
	}
	if err := reduced.Of(".step", Opacity).Way(0.02).Jumped(); err != nil {
		t.Errorf("the part that fades in where the browser asks for less motion: %v (opacity: %.2f)", err, reduced.Of(".step", Opacity))
	}
}

// styleSheet is the style sheet of the web interface, which the pages of the tests have.
func styleSheet(t *testing.T) string {
	t.Helper()
	css, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "mygo", "web", "src", "theme.css"))
	if err != nil {
		t.Fatal(err)
	}
	return string(css)
}

// The style sheet of the web interface moves what it says it moves, in a browser: the step of a sheet that comes from the end slides in
// from the right and fades in, the one that comes back slides in from the left, a row that arrives grows from nothing and one that leaves
// folds away, each on the springs of the page, and none moves where the browser asks for less motion. The elements are those that the
// scripts of the page make (overlay.ts, row-memory.ts); that they make them is held by their own tests.
func TestTheStyleSheetOfTheWebInterfaceMovesTheStepsAndTheRowsOnItsSprings(t *testing.T) {
	tab, base := serve(t, page(`<!doctype html><title>web</title><link rel="icon" href="data:,"><style>`+styleSheet(t)+`</style>
<div id="sheet" class="open"><div id="sheetBody"><div class="sheetstep">the field</div></div></div>
<div id="groupList" class="list nlist"><div class="nrow"><div class="nclip"><div class="item" style="height:60px">services</div></div></div></div>`))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	step := func(way string) string {
		return `const next = document.createElement("div"); next.className = "sheetstep ` + way + `"; next.textContent = "the next step"; document.getElementById("sheetBody").replaceChildren(next);`
	}
	const (
		sel  = "#sheetBody .sheetstep"
		rows = "#groupList .nrow:last-child"
	)

	// A step that comes from the end slides in from it, 40 px, and fades in, on the default spring of space and of effects.
	forward := watch(t, tab, step("forward"), sel)
	show(t, "the step that comes forward, its left", forward.Of(sel, Left), 0.5)
	show(t, "the step that comes forward, its opacity", forward.Of(sel, Opacity), 0.02)
	if err := forward.Of(sel, Left).Way(0.5).Eased(20, 4, 3); err != nil {
		t.Errorf("the step that comes forward: %v (left: %.1f)", err, forward.Of(sel, Left))
	}
	if way := forward.Of(sel, Left).Way(0.5); way.From <= way.To {
		t.Errorf("the step that comes forward starts at %.1f and ends at %.1f: it came from the start", way.From, way.To)
	}
	if err := forward.Of(sel, Opacity).Way(0.02).Eased(0.5, 2, 0.05); err != nil {
		t.Errorf("the step that comes forward fades in: %v (opacity: %.2f)", err, forward.Of(sel, Opacity))
	}
	if got := forward.Ran(sel); !slices.Equal(got, []string{"fadeIn", "vtFromEnd"}) {
		t.Errorf("the animations that ran on the step that came forward: %v, want fadeIn and vtFromEnd", got)
	}

	// The one that comes back is from the start.
	back := watch(t, tab, step("back"), sel)
	show(t, "the step that comes back, its left", back.Of(sel, Left), 0.5)
	if err := back.Of(sel, Left).Way(0.5).Eased(20, 4, 3); err != nil {
		t.Errorf("the step that comes back: %v (left: %.1f)", err, back.Of(sel, Left))
	}
	if way := back.Of(sel, Left).Way(0.5); way.From >= way.To {
		t.Errorf("the step that comes back starts at %.1f and ends at %.1f: it came from the end", way.From, way.To)
	}
	if got := back.Ran(sel); !slices.Equal(got, []string{"fadeIn", "vtFromStart"}) {
		t.Errorf("the animations that ran on the step that came back: %v, want fadeIn and vtFromStart", got)
	}

	// A row that arrives grows from nothing to its height, and fades in; one that leaves folds away, and fades out.
	arrive := watch(t, tab, `const row = document.createElement("div"); row.className = "nrow arriving";
		row.innerHTML = '<div class="nclip"><div class="item" style="height:60px">mobile</div></div>'; document.getElementById("groupList").append(row);`, rows)
	show(t, "the row that arrives, its height", arrive.Of(rows, Height), 0.5)
	if err := arrive.Of(rows, Height).Way(0.5).Eased(40, 3, 5); err != nil {
		t.Errorf("the row that arrives: %v (height: %.1f)", err, arrive.Of(rows, Height))
	}
	if way := arrive.Of(rows, Height).Way(0.5); way.From > 5 || way.To < 55 {
		t.Errorf("the row that arrives grows from %.1f to %.1f, want from nothing to its 60", way.From, way.To)
	}
	leave := watch(t, tab, `document.querySelector("#groupList .nrow:last-child").classList.add("leaving");`, rows)
	show(t, "the row that leaves, its height", leave.Of(rows, Height), 0.5)
	if err := leave.Of(rows, Height).Way(0.5).Eased(40, 3, 5); err != nil {
		t.Errorf("the row that leaves: %v (height: %.1f)", err, leave.Of(rows, Height))
	}
	if err := leave.Of(rows, Opacity).Way(0.02).Eased(0.5, 2, 0.05); err != nil {
		t.Errorf("the row that leaves fades out: %v (opacity: %.2f)", err, leave.Of(rows, Opacity))
	}

	// Where the browser asks for less motion nothing is seen on its way.
	if err := Emulate(tab, "light", true); err != nil {
		t.Fatal(err)
	}
	still := watch(t, tab, step("forward"), sel)
	show(t, "the step that comes forward where the browser asks for less motion, its left", still.Of(sel, Left), 0.5)
	if err := still.Of(sel, Left).Way(0.5).Jumped(); err != nil {
		t.Errorf("the step that comes forward where the browser asks for less motion: %v (left: %.1f)", err, still.Of(sel, Left))
	}
	if err := still.Of(sel, Opacity).Way(0.02).Jumped(); err != nil {
		t.Errorf("the step that fades in where the browser asks for less motion: %v (opacity: %.2f)", err, still.Of(sel, Opacity))
	}
	const row = "#groupList .nrow:first-child"
	folded := watch(t, tab, `document.querySelector("#groupList .nrow:first-child").classList.add("leaving");`, row)
	show(t, "the row that leaves where the browser asks for less motion, its height", folded.Of(row, Height), 0.5)
	if err := folded.Of(row, Height).Way(0.5).Jumped(); err != nil {
		t.Errorf("the row that leaves where the browser asks for less motion: %v (height: %.1f)", err, folded.Of(row, Height))
	}
}

// The page moves as the person chose for this browser (the setting of the animation: theme.ts sets data-motion-pref on the page), or
// as the system asks where the person chose nothing: *reduced* moves nothing though the browser asks for no less, *full* moves
// though the browser asks for less, and *system* does what the browser asks.
func TestTheStyleSheetOfTheWebInterfaceFollowsTheMotionSettingOfThePage(t *testing.T) {
	tab, base := serve(t, page(`<!doctype html><title>web</title><link rel="icon" href="data:,"><style>`+styleSheet(t)+`</style>
<div id="sheet" class="open"><div id="sheetBody"><div class="sheetstep">the field</div></div></div>`))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	const (
		sel     = "#sheetBody .sheetstep"
		forward = `const next = document.createElement("div"); next.className = "sheetstep forward"; next.textContent = "the next step"; document.getElementById("sheetBody").replaceChildren(next);`
	)
	choose := func(choice string) {
		t.Helper()
		if _, err := chromedp.Run(tab, chromedp.Evaluate[chromedp.Void](`document.documentElement.dataset.motionPref = "`+choice+`"`)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		choice string
		reduce bool // whether the browser asks for less motion
		moves  bool // whether the step is seen on its way
	}{
		{"reduced", false, false},
		{"full", true, true},
		{"system", true, false},
		{"system", false, true},
		{"full", false, true},
	} {
		if err := Emulate(tab, "light", c.reduce); err != nil {
			t.Fatal(err)
		}
		choose(c.choice)
		recording := watch(t, tab, forward, sel)
		left := recording.Of(sel, Left)
		show(t, fmt.Sprintf("the setting %s, where the browser asks for less motion: %v, its left", c.choice, c.reduce), left, 0.5)
		if c.moves {
			if err := left.Way(0.5).Eased(20, 4, 3); err != nil {
				t.Errorf("the setting %s, the browser asks for less motion: %v: %v (left: %.1f)", c.choice, c.reduce, err, left)
			}
		} else if err := left.Way(0.5).Jumped(); err != nil {
			t.Errorf("the setting %s, the browser asks for less motion: %v: %v (left: %.1f)", c.choice, c.reduce, err, left)
		}
	}
}
