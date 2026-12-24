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
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The checks of awake on touch are run here on a page of a picture that has the policy, and on the same page broken in one place: a
// check that the one passes and the other does not fail is one that cannot fail, and the check of the web interface would pass whatever
// the interface did. The page is scaled down in time, as the checks are (scaled), so that a test takes seconds and not a minute.
//
// The picture asks for a frame about thirty times a second (a timer, then requestAnimationFrame, as the pictures of the interface do)
// while it is awake: from the page being shown for a time, from a touch for a tail, and for as long as the pointer is over it. It asks
// for none while the tab is hidden, and with less motion a touch asks for the one frame that paints it. What `break` says of it is
// what it does wrong:
//
//	never    asks for frames for ever          slow     rests long after its entrance and its tail
//	deaf     is not woken by the pointer       letgo    is not held awake by the pointer that is over it
//	cut      has no tail: it stops at once     long     has a tail that is far too long
//	hidden   goes on asking while it is hidden motion   moves where the motion is reduced
const awakePage = `<!doctype html><title>awake</title><link rel="icon" href="data:,">
<style>body { margin: 0; } #picture { position: absolute; left: 100px; top: 100px; width: 300px; height: 200px; background: #cde; }</style>
<div id="picture"></div>
<script>
(() => {
	const query = new URLSearchParams(location.search);
	const broken = new Set((query.get("break") ?? "").split(","));
	const tail = broken.has("long") ? 2500 : broken.has("cut") ? 0 : 600;
	const shown = broken.has("slow") ? 2500 : 300;
	const reduced = matchMedia("(prefers-reduced-motion: reduce)");
	let until = performance.now() + shown;
	let held = false;
	let running = false;
	let timer = 0;
	let frame = 0;
	const tick = () => {
		running = false;
		if (document.hidden && !broken.has("hidden")) return;
		if (reduced.matches && !broken.has("motion")) return;
		if (broken.has("never") || held || performance.now() < until) {
			running = true;
			timer = setTimeout(() => { frame = requestAnimationFrame(tick); }, 33);
		}
	};
	const wake = () => {
		if (broken.has("deaf")) return;
		if (reduced.matches && !broken.has("motion")) {
			requestAnimationFrame(() => {}); // The frame that paints the touch.
			return;
		}
		until = performance.now() + tail;
		if (!running) {
			running = true;
			frame = requestAnimationFrame(tick);
		}
	};
	if (broken.has("hidden")) {
		// A loop of messages, which a hidden page does not throttle as it does its timers.
		const channel = new MessageChannel();
		let last = 0;
		channel.port1.onmessage = () => {
			if (document.hidden && performance.now() - last > 33) { last = performance.now(); requestAnimationFrame(() => {}); }
			channel.port2.postMessage(0);
		};
		channel.port2.postMessage(0);
	}
	const picture = document.getElementById("picture");
	picture.addEventListener("pointermove", wake);
	picture.addEventListener("pointerenter", () => { held = !broken.has("letgo"); wake(); });
	picture.addEventListener("pointerleave", () => { held = false; wake(); });
	addEventListener("visibilitychange", () => {
		if (!document.hidden) return wake();
		if (broken.has("hidden")) return;
		// A page that is hidden gives up the frames that it was waiting for, and asks for none.
		clearTimeout(timer);
		cancelAnimationFrame(frame);
		running = false;
	});
	if (!reduced.matches || broken.has("motion")) { running = true; frame = requestAnimationFrame(tick); }
})();
</script>`

// scaled are the numbers of the policy, in a fifth of the time or less: the tail of the page above is 600 ms.
func scaled(report func(string, ...any)) Awake {
	return Awake{
		Entrance: 300 * time.Millisecond, Tail: 600 * time.Millisecond, Slack: 600 * time.Millisecond, Quiet: 500 * time.Millisecond,
		Rest: 1200 * time.Millisecond, Beat: 400 * time.Millisecond, Rate: 30, Poll: 50 * time.Millisecond, Report: report,
	}
}

// open loads the page broken in the ways, and says when it was shown.
func open(t *testing.T, tab context.Context, base string, broken ...string) time.Time {
	t.Helper()
	// The browser keeps the pointer where it was, and a page that loads under it is touched by it.
	if err := Away(tab); err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/?break="+strings.Join(broken, ","))); err != nil {
		t.Fatal(err)
	}
	return time.Now()
}

func TestTheChecksPassAPictureThatKeepsThePolicy(t *testing.T) {
	tab, base := serve(t, page(awakePage))
	if err := CountFrames(tab); err != nil {
		t.Fatal(err)
	}
	var said []string
	a := scaled(func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) })
	const picture = "#picture"

	shown := open(t, tab, base)
	if err := a.Picture(tab, "the picture", picture, shown); err != nil {
		t.Fatalf("a picture that keeps the policy fails: %v\nsaid:\n%s", err, strings.Join(said, "\n"))
	}
	for _, want := range []string{
		`the picture: the page had asked for its last frame by [0-9.]+ s after it was shown \(the entrance of 0\.3 s and the tail of 0\.6 s\)`,
		`at rest, before the pointer came to the picture: the page asked for no frame in 1\.2 s`,
		`the pointer came to the picture: the page asked for \d+ frames in 0\.4 s`,
		`the pointer was over the picture, for 1\.2 s: the page asked for \d+ frames`,
		`the pointer left the picture: the page had asked for its last frame by [0-9.]+ s after it \(a tail of 0\.6 s\)`,
		`at rest, after the pointer left the picture: the page asked for no frame in 0\.4 s`,
	} {
		if !regexp.MustCompile(want).MatchString(strings.Join(said, "\n")) {
			t.Errorf("the checks did not say %q:\n%s", want, strings.Join(said, "\n"))
		}
	}

	// A page that is hidden asks for no frame while its tab is, whether the pointer is still over its picture or it is in the tail of a touch,
	// and rests once it is shown.
	touch := func() error { return Pointer(tab, picture) }
	for _, held := range []bool{false, true} {
		said = nil
		shown = open(t, tab, base)
		if _, err := a.Rests(tab, shown); err != nil {
			t.Fatal(err)
		}
		if err := a.Hidden(tab, touch, held); err != nil {
			t.Fatalf("a picture that asks for no frame while its tab is hidden (the pointer held: %v) fails: %v\nsaid:\n%s", held, err, strings.Join(said, "\n"))
		}
		if hidden, err := chromedp.Run(tab, chromedp.Evaluate[bool]("document.hidden")); err != nil || hidden {
			t.Errorf("the tab is left hidden (%v, %v)", hidden, err)
		}
		if want := `its tab hidden, (in the tail of a touch|with the pointer held over the picture): the page asked for no frame in 0\.4 s`; !regexp.MustCompile(want).MatchString(strings.Join(said, "\n")) {
			t.Errorf("the checks did not say %q:\n%s", want, strings.Join(said, "\n"))
		}
	}

	// With the motion reduced, a touch paints the frame that it paints and no more.
	said = nil
	if err := Emulate(tab, "light", true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Emulate(tab, "light", false) })
	open(t, tab, base)
	if err := a.Still(tab, "the picture", picture, nil); err != nil {
		t.Fatalf("a picture that keeps still with less motion fails: %v\nsaid:\n%s", err, strings.Join(said, "\n"))
	}
}

// Each of these is a picture that breaks one rule of the policy. The failure says which, and that it is the check that was meant to
// see it that does.
func TestTheChecksFailAPictureThatBreaksThePolicy(t *testing.T) {
	tab, base := serve(t, page(awakePage))
	if err := CountFrames(tab); err != nil {
		t.Fatal(err)
	}
	a := scaled(nil)
	const picture = "#picture"
	t.Cleanup(func() { _ = Emulate(tab, "light", false) })
	for _, c := range []struct {
		name   string
		broken string
		check  func(shown time.Time) error
		want   string
	}{
		{"a picture that never rests", "never", func(shown time.Time) error { return a.Picture(tab, "the picture", picture, shown) }, "it never rests"},
		{"a picture that rests long after its entrance and its tail", "slow", func(shown time.Time) error { return a.Picture(tab, "the picture", picture, shown) }, "it never rests"},
		{"a pointer that does not wake the picture", "deaf", func(shown time.Time) error { return a.Picture(tab, "the picture", picture, shown) }, "it is not woken by it"},
		{"a pointer that wakes the picture for its tail only", "letgo", func(shown time.Time) error { return a.Picture(tab, "the picture", picture, shown) }, "it does not hold the picture awake"},
		{"a picture that is cut off where its tail should ease it out", "cut", func(shown time.Time) error { return a.Picture(tab, "the picture", picture, shown) }, "which is no tail"},
		{"a tail that is too long", "long", func(shown time.Time) error { return a.Picture(tab, "the picture", picture, shown) }, "it never rests"},
		{"a page that goes on asking while its tab is hidden, in the tail of a touch", "hidden", func(time.Time) error {
			return a.Hidden(tab, func() error { return Pointer(tab, picture) }, false)
		}, "its tab hidden, in the tail of a touch"},
		{"a page that goes on asking while its tab is hidden, with the pointer over it", "hidden", func(time.Time) error {
			return a.Hidden(tab, func() error { return Pointer(tab, picture) }, true)
		}, "its tab hidden, with the pointer held over the picture"},
		{"a picture that moves where the motion is reduced", "motion", func(time.Time) error {
			if err := Emulate(tab, "light", true); err != nil {
				return err
			}
			return a.Still(tab, "the picture", picture, nil)
		}, "with less motion"},
	} {
		t.Run(c.name, func(t *testing.T) {
			shown := open(t, tab, base, c.broken)
			err := c.check(shown)
			if err == nil {
				t.Fatalf("the checks pass %s", c.name)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("the failure is\n%v\nwant it to say %q", err, c.want)
			}
			// The tab is shown again, and the motion is as it was, whatever the check did.
			if hidden, _ := chromedp.Run(tab, chromedp.Evaluate[bool]("document.hidden")); hidden {
				t.Error("the tab is left hidden by a check that failed")
			}
			_ = Emulate(tab, "light", false)
		})
	}
}

// A picture that is not on the page is not one at rest.
func TestTheChecksFailWhereThePictureIsNotOnThePage(t *testing.T) {
	tab, base := serve(t, page(awakePage))
	if err := CountFrames(tab); err != nil {
		t.Fatal(err)
	}
	shown := open(t, tab, base)
	if err := scaled(nil).Picture(tab, "the map", "#map", shown); err == nil || !strings.Contains(err.Error(), "the page has no the map (#map)") {
		t.Errorf("a picture that is not on the page was checked: %v", err)
	}
	if err := Pointer(tab, "#map"); err == nil || !strings.Contains(err.Error(), "nothing to take the pointer to") {
		t.Errorf("the pointer was taken to what is not on the page: %v", err)
	}
}

// Hide makes the page say that it is hidden and the browser run no frame for it, and what it gives shows the tab again.
func TestHideHidesTheTabAndShowShowsIt(t *testing.T) {
	tab, base := serve(t, page(`<!doctype html><title>frames</title><link rel="icon" href="data:,">
<script>
	window.changes = [];
	document.addEventListener("visibilitychange", () => window.changes.push(document.visibilityState));
	const loop = () => requestAnimationFrame(loop);
	loop();
</script>`))
	if err := CountFrames(tab); err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	// A page that loops runs frames as it loads: some are waited for, in the time that the browser takes, and not for the time that is enough
	// on a computer that is not busy.
	waitFor(t, browserWait, "a page that loops to run 5 frames", func() (bool, string) {
		ran, err := FramesRan(tab)
		return err == nil && ran >= 5, fmt.Sprintf("%d frames ran (%v)", ran, err)
	})

	show, err := Hide(tab)
	if err != nil {
		t.Fatal(err)
	}
	// The frame that was under way as the tab was hidden may run after it: the count is taken once it has stood still for a moment. A hidden
	// page then runs no more, however long it is watched.
	hidden := standsStill(func() int { ran, _ := FramesRan(tab); return ran }, 300*time.Millisecond, 5*time.Second)
	time.Sleep(watchedAtRest)
	if later, _ := FramesRan(tab); later != hidden {
		t.Errorf("a hidden page ran %d frames in %v", later-hidden, watchedAtRest)
	}
	if err := show(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, browserWait, "a page that is shown again to run a frame", func() (bool, string) {
		shown, err := FramesRan(tab)
		return err == nil && shown > hidden, fmt.Sprintf("a page that is shown again ran no frame (%d, then %d; %v)", hidden, shown, err)
	})
	changes, err := chromedp.Run(tab, chromedp.Evaluate[string](`window.changes.join(",")`))
	if err != nil || changes != "hidden,visible" {
		t.Errorf("the page was told of the changes of its visibility %q (%v), want hidden and then visible", changes, err)
	}
}

func TestAPageIsTouchedAtAQuarterOfItsRateAtTheLeast(t *testing.T) {
	for _, c := range []struct {
		a    Awake
		want int
	}{
		{WebAwake, 7},
		{Awake{Rate: 30, Beat: 400 * time.Millisecond}, 3},
		{Awake{Rate: 3, Beat: 100 * time.Millisecond}, 1},
	} {
		if got := c.a.risesBy(); got != c.want {
			t.Errorf("a picture of %d frames a second is to rise by %d in %v, got %d", c.a.Rate, c.want, c.a.Beat, got)
		}
	}
}

// The numbers of the checks are those of the interface: its tail, the burst of its entrance and the rate of its frames.
func TestTheNumbersOfTheWebInterfaceAreTheOnesOfItsClock(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	var source []byte
	for ; ; dir = filepath.Dir(dir) {
		if source, err = os.ReadFile(filepath.Join(dir, "mygo", "web", "src", "awake.ts")); err == nil {
			break
		}
		if filepath.Dir(dir) == dir {
			t.Skip("no repository to read the interface from")
		}
	}
	number := func(name string) int {
		match := regexp.MustCompile(`export const ` + name + ` = (\d+);`).FindSubmatch(source)
		if match == nil {
			t.Fatalf("no constant %s in awake.ts", name)
		}
		n, _ := strconv.Atoi(string(match[1]))
		return n
	}
	if got := time.Duration(number("WEB_TAIL")) * time.Millisecond; got != WebAwake.Tail {
		t.Errorf("the tail of the interface is %v, and the checks hold it to %v", got, WebAwake.Tail)
	}
	if got := time.Duration(number("ENTRANCE_BURST")) * time.Millisecond; got != WebAwake.Entrance {
		t.Errorf("the entrance of the interface is %v, and the checks hold it to %v", got, WebAwake.Entrance)
	}
	if got := number("AWAKE_RATE"); got != WebAwake.Rate {
		t.Errorf("the interface asks for %d frames a second, and the checks take %d", got, WebAwake.Rate)
	}
	// The pointer is held over a picture for whole beats that outlast its tail, or a picture that it wakes for a tail only would not be seen to rest.
	for name, a := range map[string]Awake{"the web interface": WebAwake, "the page of the tests": scaled(nil)} {
		if held := time.Duration(a.holdFor()/a.Beat) * a.Beat; held <= a.Tail {
			t.Errorf("%s: the pointer is held over a picture for %v in whole beats of %v, which does not outlast its tail of %v", name, held, a.Beat, a.Tail)
		}
	}
}
