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
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestTheCountOfFramesIsReadFromWhatThePageSays(t *testing.T) {
	for text, want := range map[string]framesCounted{
		`{"asked":12,"ran":10}`: {Asked: 12, Ran: 10},
		`{"asked":0,"ran":0}`:   {},
	} {
		if got, err := parseFrames(text); err != nil || got != want {
			t.Errorf("parseFrames(%s) = %+v, %v, want %+v", text, got, err, want)
		}
	}
	// A page that does not count is not a page at rest, and a page that says nonsense is not read.
	if _, err := parseFrames(""); err == nil || !strings.Contains(err.Error(), "CountFrames has to be called before it loads") {
		t.Errorf("a page that counts nothing was read: %v", err)
	}
	if _, err := parseFrames("{"); err == nil {
		t.Error("what is no JSON was read")
	}
	if script := FrameCountScript(); !strings.Contains(script, "requestAnimationFrame") || strings.Count(script, "__vfoxFrameCount") < 2 {
		t.Errorf("the script of the count does not wrap requestAnimationFrame: %s", script)
	}
}

// A page that asks for frames while something moves and for none at rest is told apart from one that never rests: the count of the calls
// of requestAnimationFrame grows while it moves and stands still when it does not. The calls that the page makes as it loads are
// counted too, which is what installing the script before the page loads is for.
func TestTheCountOfFramesSeesAPageThatMovesAndThenRests(t *testing.T) {
	tab, base := serve(t, page(`<!doctype html><title>frames</title><link rel="icon" href="data:,">
<script>
	// Asks for frames, as a picture that is awake does, from the moment that it loads, until it rests; asks again when it is touched.
	let left = 12;
	const move = () => { if (--left > 0) requestAnimationFrame(move); };
	requestAnimationFrame(move);
	window.touch = () => { left = 25; requestAnimationFrame(move); };
	// The function that the page took at its first line is the wrapper, and not the one of the browser.
	window.took = requestAnimationFrame.toString().includes("count.asked");
</script>`))
	if _, err := FramesAsked(tab); err == nil {
		t.Error("a tab that was not told to count has a count")
	}
	if err := CountFrames(tab); err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	if took, err := chromedp.Run(tab, chromedp.Evaluate[bool]("window.took")); err != nil || !took {
		t.Fatalf("the page took the function of the browser, not the one that counts: %v %v", took, err)
	}
	// It moved as it loaded, and rests: no more frames are asked for, however long the wait. How long the browser takes to run the 12 frames of
	// the entrance is its own (a computer that is busy takes longer), so they are waited for until every one that was asked for has run.
	var rested int
	waitFor(t, browserWait, "the page to ask for the 12 frames of its entrance, and the browser to run them", func() (bool, string) {
		counted, err := readFrames(tab)
		if err != nil {
			return false, err.Error()
		}
		rested = counted.Asked
		return counted.Asked >= 12 && counted.Ran == counted.Asked, fmt.Sprintf("it asked for %d frames and %d ran", counted.Asked, counted.Ran)
	})
	time.Sleep(watchedAtRest)
	if again, _ := FramesAsked(tab); again != rested {
		t.Errorf("a page at rest asked for frames: %d, then %d", rested, again)
	}
	// A touch wakes it: 25 more, which the browser runs, and then it rests again.
	if _, err := chromedp.Run(tab, chromedp.Evaluate[chromedp.Void]("window.touch()")); err != nil {
		t.Fatal(err)
	}
	var woken int
	waitFor(t, browserWait, "the touch to ask for 25 frames, and the browser to run them all", func() (bool, string) {
		counted, err := readFrames(tab)
		if err != nil {
			return false, err.Error()
		}
		woken = counted.Asked
		return counted.Asked-rested >= 25 && counted.Ran == counted.Asked,
			fmt.Sprintf("a touch asked for %d frames, and %d of %d ran, want 25 and all", counted.Asked-rested, counted.Ran, counted.Asked)
	})
	time.Sleep(watchedAtRest)
	if again, _ := FramesAsked(tab); again != woken {
		t.Errorf("a page that rested again asked for frames: %d, then %d", woken, again)
	}
}
