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
	"encoding/json"
	"fmt"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// A page held to the policy of awake on touch (docs/en/dev/design-system.md#awake-on-touch): its pictures ask the browser for frames
// as the page is shown, while the pointer is over them and for a tail after the last of that, and then they rest, and ask for none; a
// page that is hidden asks for none at all; and with the motion reduced nothing that touches them has them move. What the checks
// read is the count of the calls of requestAnimationFrame (CountFrames), which has to be on before the page loads; what they do to the
// page is what a person does: the pointer comes to a picture and goes, the tab is hidden by minimising its window.
//
// The checks are written in the order that they are made in, each after what the one before it left: Picture runs them for one picture,
// Hidden for a page that is awake, and Still for a page that is told to keep still. Awake says how long they wait, which a test of them
// scales down to run them on pages of its own that keep the policy or break it in one place (awakecheck_test.go).

// Awake are the numbers of the policy that a page is held to.
type Awake struct {
	// Entrance is the longest burst of full energy that a picture has as its page is shown (the web interface's: 1.4 s), and Tail how
	// long it keeps asking for frames after the last touch (8 s).
	Entrance, Tail time.Duration
	// Slack is how much later than the policy a page may rest on a computer that is busy with other work.
	Slack time.Duration
	// Quiet is how long the count of the frames that the page asked for stands still for the page to be taken for one at rest.
	Quiet time.Duration
	// Rest is how long a page at rest is watched, and Beat how long the frames that a touch asks for are counted for: a picture that is
	// awake asks for Rate of them in a second, and the checks take a quarter of that at the least, which a computer that is busy still
	// draws.
	Rest, Beat time.Duration
	Rate       int
	// Hold is how long the pointer stays over a picture that is checked, where it is not as long as it takes to outlast the tail of the
	// picture, which it is where it is zero (holdFor).
	Hold time.Duration
	// Poll is how often the count is read while the page is watched.
	Poll time.Duration
	// Report says what was seen, as a line; it may be nil.
	Report func(format string, args ...any)
}

// WebAwake are the numbers of the web interface: its tail is 8 s (mygo/web/src/awake.ts, WEB_TAIL).
var WebAwake = Awake{
	Entrance: 1400 * time.Millisecond, Tail: 8 * time.Second, Slack: 2 * time.Second, Quiet: 1500 * time.Millisecond,
	Rest: 10 * time.Second, Beat: time.Second, Rate: 30, Poll: 250 * time.Millisecond,
}

func (a Awake) say(format string, args ...any) {
	if a.Report != nil {
		a.Report(format, args...)
	}
}

// risesBy is how many frames a touched picture asks for in a Beat at the least.
func (a Awake) risesBy() int { return max(a.Rate*int(a.Beat/time.Millisecond)/4000, 1) }

// holdFor is how long the pointer is held over a picture: the whole beats of it, which Holds counts, outlast its tail, so that a picture that
// the pointer wakes for a tail only is seen to go to rest under it; or Hold, where it is set.
func (a Awake) holdFor() time.Duration {
	if a.Hold > 0 {
		return a.Hold
	}
	return a.Tail + a.Beat + a.Beat/2
}

// seconds says a duration in seconds, for a message.
func seconds(d time.Duration) float64 { return d.Seconds() }

// sleep waits for the time, or for the end of the tab.
func sleep(tab context.Context, d time.Duration) error {
	select {
	case <-tab.Done():
		return tab.Err()
	case <-time.After(d):
		return nil
	}
}

// Rests waits for the page to come to rest after it was shown, or touched, at since: the entrance, which holds its pictures awake, and
// their tail are over by Entrance and Tail after it, and a busy computer may be Slack late. It says when the count of the frames that
// the page asked for last changed after since, which is when the page rested at the latest.
func (a Awake) Rests(tab context.Context, since time.Time) (time.Duration, error) {
	return a.rests(tab, "it was shown", fmt.Sprintf("the page is at rest by the entrance of %.1f s and the tail of %.1f s that follows it", seconds(a.Entrance), seconds(a.Tail)),
		since, a.Entrance+a.Tail+a.Slack)
}

// rests is Rests for a page that is to have asked for its last frame by latest after since, which the policy of what happened at since says
// (a clause, such as "the page is at rest by the tail of 8.0 s").
func (a Awake) rests(tab context.Context, what, policy string, since time.Time, latest time.Duration) (time.Duration, error) {
	last, err := FramesAsked(tab)
	if err != nil {
		return 0, err
	}
	changed := time.Now()
	for {
		if err := sleep(tab, a.Poll); err != nil {
			return 0, err
		}
		count, err := FramesAsked(tab)
		if err != nil {
			return 0, err
		}
		now := time.Now()
		if count != last {
			last, changed = count, now
			if changed.Sub(since) > latest {
				return 0, fmt.Errorf("the page asked for a frame %.1f s after %s (%d frames in all), where %s, by %.1f s at the latest even on a computer that is busy: it never rests",
					seconds(changed.Sub(since)), what, count, policy, seconds(latest))
			}
		}
		if now.Sub(changed) >= a.Quiet {
			return max(changed.Sub(since), 0), nil
		}
	}
}

// StaysAtRest watches the page for the time, in which it asks for no frame, and gives the count that it stood at.
func (a Awake) StaysAtRest(tab context.Context, what string, watch time.Duration) (int, error) {
	start, err := FramesAsked(tab)
	if err != nil {
		return 0, err
	}
	began := time.Now()
	for time.Since(began) < watch {
		if err := sleep(tab, min(a.Poll, watch-time.Since(began))); err != nil {
			return 0, err
		}
		count, err := FramesAsked(tab)
		if err != nil {
			return 0, err
		}
		if count != start {
			return 0, fmt.Errorf("the page asked for %d frames in the %.1f s that it was at rest (%s), the first of them %.1f s into it: a page at rest asks for none",
				count-start, seconds(watch), what, seconds(time.Since(began)))
		}
	}
	a.say("at rest, %s: the page asked for no frame in %.1f s, the count standing at %d", what, seconds(watch), start)
	return start, nil
}

// Rises does what touches the page and sees it ask for frames in the Beat that follows: a picture that is touched is awake.
func (a Awake) Rises(tab context.Context, what string, touch func() error) error {
	before, err := FramesAsked(tab)
	if err != nil {
		return err
	}
	if err := touch(); err != nil {
		return err
	}
	if err := sleep(tab, a.Beat); err != nil {
		return err
	}
	after, err := FramesAsked(tab)
	if err != nil {
		return err
	}
	if got := after - before; got < a.risesBy() {
		return fmt.Errorf("the page asked for %d frames in the %.1f s after %s, where a picture asks for %d a second and the least that is taken is %d in the %.1f s: "+
			"it is not woken by it", got, seconds(a.Beat), what, a.Rate, a.risesBy(), seconds(a.Beat))
	}
	a.say("%s: the page asked for %d frames in %.1f s", what, after-before, seconds(a.Beat))
	return nil
}

// Holds watches the page for the time, in which something holds it awake, and sees it ask for frames in each Beat of it: a picture that
// the pointer is over is awake for as long as the pointer is over it, and not for a tail only.
func (a Awake) Holds(tab context.Context, what string, hold time.Duration) error {
	total := 0
	for beat := range int(hold / a.Beat) {
		before, err := FramesAsked(tab)
		if err != nil {
			return err
		}
		if err := sleep(tab, a.Beat); err != nil {
			return err
		}
		after, err := FramesAsked(tab)
		if err != nil {
			return err
		}
		if got := after - before; got < a.risesBy() {
			return fmt.Errorf("the page asked for %d frames in beat %d of the %.1f s that %s, where the least that is taken is %d: it does not hold the picture awake",
				got, beat+1, seconds(hold), what, a.risesBy())
		}
		total += after - before
	}
	a.say("%s, for %.1f s: the page asked for %d frames", what, seconds(hold), total)
	return nil
}

// StopsAfter sees the page come to rest after what touched it ended, at the mark: it does not stop at once, as the energy of its
// motion would be cut off, but asks for frames for a tail (in the first Beat after it ended), has asked for its last by Tail and Slack
// after it, and asks for no more for the time that it is watched.
func (a Awake) StopsAfter(tab context.Context, what string, mark time.Time, watch time.Duration) error {
	first, err := FramesAsked(tab)
	if err != nil {
		return err
	}
	if err := sleep(tab, a.Beat); err != nil {
		return err
	}
	tail, err := FramesAsked(tab)
	if err != nil {
		return err
	}
	// The energy eases out across the tail, and the frames that draw it go on at their rate: the first Beat of it asks for as many as a touch does.
	if got := tail - first; got < a.risesBy() {
		return fmt.Errorf("the page asked for %d frames in the %.1f s after %s, which is no tail (it asks for at least %d in a Beat that a touch holds it awake in): "+
			"its motion is cut off where the energy should ease out", got, seconds(a.Beat), what, a.risesBy())
	}
	rested, err := a.rests(tab, what, fmt.Sprintf("the page is at rest by the tail of %.1f s", seconds(a.Tail)), mark, a.Tail+a.Slack)
	if err != nil {
		return err
	}
	a.say("%s: the page had asked for its last frame by %.1f s after it (a tail of %.1f s)", what, seconds(rested), seconds(a.Tail))
	_, err = a.StaysAtRest(tab, "after "+what, watch)
	return err
}

// Picture holds a picture to the policy, from the page that has it being shown at shown: it is scrolled into view and comes to rest, stays
// at rest, is awake while the pointer is over it, for longer than its tail, and rests after the pointer has gone.
func (a Awake) Picture(tab context.Context, name, selector string, shown time.Time) (err error) {
	defer awayAfter(tab, &err)
	scrolled, err := Reveal(tab, name, selector)
	if err != nil {
		return err
	}
	rested, err := a.Rests(tab, later(shown, scrolled))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	a.say("%s: the page had asked for its last frame by %.1f s after it was shown (the entrance of %.1f s and the tail of %.1f s)", name, seconds(rested), seconds(a.Entrance), seconds(a.Tail))
	if _, err := a.StaysAtRest(tab, "before the pointer came to "+name, a.Rest); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := a.Rises(tab, "the pointer came to "+name, func() error { return Pointer(tab, selector) }); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := a.Holds(tab, "the pointer was over "+name, a.holdFor()); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	left := time.Now()
	if err := Away(tab); err != nil {
		return err
	}
	if err := a.StopsAfter(tab, "the pointer left "+name, left, a.Rest/3); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// Reveal scrolls the picture that the selector picks into view, which is a touch of it, and says when. name is what the picture is called in
// a message.
func Reveal(tab context.Context, name, selector string) (time.Time, error) {
	found, err := chromedp.Run(tab, chromedp.Evaluate[bool](fmt.Sprintf(
		`(() => { const picture = document.querySelector(%q); if (!picture) return false; picture.scrollIntoView({block: "center"}); return true; })()`, selector)))
	if err != nil {
		return time.Time{}, fmt.Errorf("scrolling %s into view: %w", name, err)
	}
	if !found {
		return time.Time{}, fmt.Errorf("the page has no %s (%s)", name, selector)
	}
	return time.Now(), nil
}

// Point is a place in the window, in CSS pixels.
type Point struct{ X, Y float64 }

// PointerAt moves the pointer to the point, as a person's mouse does.
func PointerAt(tab context.Context, at Point) error {
	if err := chromedp.Do(tab, chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, at.X, at.Y)); err != nil {
		return fmt.Errorf("moving the pointer to (%.0f, %.0f): %w", at.X, at.Y, err)
	}
	return nil
}

// Pointer moves the pointer to the middle of the element that the selector picks, as a person's mouse does.
func Pointer(tab context.Context, selector string) error {
	text, err := chromedp.Run(tab, chromedp.Evaluate[string](fmt.Sprintf(
		`(() => { const e = document.querySelector(%q); if (!e) return ""; const b = e.getBoundingClientRect(); return JSON.stringify([b.left + b.width / 2, b.top + b.height / 2]); })()`, selector)))
	if err != nil {
		return fmt.Errorf("finding %s: %w", selector, err)
	}
	var middle [2]float64
	if text == "" || json.Unmarshal([]byte(text), &middle) != nil {
		return fmt.Errorf("the page has nothing to take the pointer to at %s", selector)
	}
	return PointerAt(tab, Point{X: middle[0], Y: middle[1]})
}

// Away takes the pointer out of the window, where it lights nothing: the pointer of a person who goes to another window.
func Away(tab context.Context) error {
	if err := chromedp.Do(tab, chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, -1, -1)); err != nil {
		return fmt.Errorf("moving the pointer out of the window: %w", err)
	}
	return nil
}

// awayAfter takes the pointer out of the window as a check ends, whatever it found: a check that failed leaves it where it lights nothing,
// and what a check that passed has to do is not left to the next to find.
func awayAfter(tab context.Context, err *error) {
	if away := Away(tab); *err == nil {
		*err = away
	}
}

// Hide hides the tab, as a person does by minimising its window (a second tab does not hide the first in a headless Chrome, which gives each
// a window of its own, and a page that is frozen is no hidden page: it runs no script), and gives what shows it again. A hidden page says
// so (document.hidden), and the browser runs no frame for it.
func Hide(tab context.Context) (show func() error, err error) {
	window, err := chromedp.Call(tab, browser.GetWindowForTarget, browser.GetWindowForTargetParams{})
	if err != nil {
		return nil, fmt.Errorf("finding the window of the tab: %w", err)
	}
	set := func(state browser.WindowState) error {
		_, err := chromedp.Call(tab, browser.SetWindowBounds, browser.SetWindowBoundsParams{WindowID: window.WindowID, Bounds: &browser.Bounds{WindowState: state}})
		return err
	}
	show = func() error {
		if err := set(browser.WindowStateNormal); err != nil {
			return fmt.Errorf("showing the window: %w", err)
		}
		return waitHidden(tab, false)
	}
	if err := set(browser.WindowStateMinimized); err != nil {
		return nil, fmt.Errorf("minimising the window: %w", err)
	}
	if err := waitHidden(tab, true); err != nil {
		_ = show()
		return nil, err
	}
	return show, nil
}

// waitHidden waits for the page to say that it is hidden, or that it is not.
func waitHidden(tab context.Context, hidden bool) error {
	for range 60 {
		now, err := chromedp.Run(tab, chromedp.Evaluate[bool]("document.hidden"))
		if err != nil {
			return err
		}
		if now == hidden {
			return nil
		}
		if err := sleep(tab, 50*time.Millisecond); err != nil {
			return err
		}
	}
	return fmt.Errorf("the page did not say that it was hidden: %v", hidden)
}

// Hidden holds a page that is awake to the policy for a page that is hidden: it asks for no frame at all while its tab is hidden, though
// it is awake, and comes to rest once it is shown again. touch wakes it, and the check sees that it is awake before it hides the tab.
// With held the pointer stays where touch put it, on the picture that it holds awake (it goes once the tab is shown again); without it
// the pointer goes first, which leaves the page in the tail of the touch.
func (a Awake) Hidden(tab context.Context, touch func() error, held bool) (err error) {
	defer awayAfter(tab, &err)
	if err := a.Rises(tab, "a touch before the tab is hidden", touch); err != nil {
		return err
	}
	what := "its tab hidden, with the pointer held over the picture"
	if !held {
		what = "its tab hidden, in the tail of a touch"
		if err := Away(tab); err != nil {
			return err
		}
	}
	show, err := Hide(tab)
	if err != nil {
		return err
	}
	// The handlers of the change of visibility run, and the frames that were asked for before it are given up.
	if err := sleep(tab, 4*a.Poll); err != nil {
		return err
	}
	_, err = a.StaysAtRest(tab, what, a.Rest/3)
	if shown := show(); err == nil {
		err = shown
	}
	if err != nil {
		return err
	}
	if held {
		if err := Away(tab); err != nil {
			return err
		}
	}
	if _, err := a.Rests(tab, time.Now()); err != nil {
		return fmt.Errorf("after its tab was shown again: %w", err)
	}
	return nil
}

// Still holds a page whose motion is reduced to the policy: what touches its pictures paints the frame that it paints (a few) and has
// them ask for no more, so that the count stands still for the time that the page is watched after the touch. touch is what touches
// the picture that the selector picks, which is the pointer coming to the middle of it where it is nil.
func (a Awake) Still(tab context.Context, what, selector string, touch func() error) (err error) {
	defer awayAfter(tab, &err)
	if touch == nil {
		touch = func() error { return Pointer(tab, selector) }
	}
	if _, err := Reveal(tab, what, selector); err != nil {
		return err
	}
	if err := sleep(tab, a.Quiet); err != nil {
		return err
	}
	if _, err := a.StaysAtRest(tab, "with less motion, before "+what+" is touched", a.Rest/3); err != nil {
		return err
	}
	before, err := FramesAsked(tab)
	if err != nil {
		return err
	}
	if err := touch(); err != nil {
		return err
	}
	if err := sleep(tab, a.Quiet); err != nil {
		return err
	}
	painted, err := FramesAsked(tab)
	if err != nil {
		return err
	}
	if painted-before > stillFrames {
		return fmt.Errorf("the page asked for %d frames as the pointer came to %s with less motion, where the one that the touch paints is all that is taken (%d): nothing is to move",
			painted-before, what, stillFrames)
	}
	// The pointer stays where it is: the picture that it is over asks for no more.
	if _, err := a.StaysAtRest(tab, "with less motion and the pointer over "+what, a.Rest/3); err != nil {
		return err
	}
	a.say("%s with less motion: the pointer over it asked for %d frames, and none after", what, painted-before)
	return Away(tab)
}

// stillFrames is how many frames a touch may ask for where nothing moves: the one that paints what the touch changes, and the one after
// it that settles the springs of the page that the pointer lights.
const stillFrames = 3
