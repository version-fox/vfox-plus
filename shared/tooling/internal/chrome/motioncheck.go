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
	"math"
	"slices"
	"strings"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

// What a page does between the frames after an action, which a screenshot cannot say: a part that comes in on a spring is in its place
// in the picture that is taken after it, and so is one that appears at once. A Recorder asks the page, in every frame that it draws
// (requestAnimationFrame), where the elements that it was told to watch are and how opaque they are, and which animations and
// transitions run on them, as DevTools has them (getBoundingClientRect, getComputedStyle, getAnimations), which includes what an
// animation makes of them: a transform that moves a part in is in its box, and a fold that grows a row is in its height. A recording
// of a click is the frames from before it until the recorder is stopped, and what it says is how a number went from the frame in
// which the element came to the frame in which the recording ended (Way): the frames that saw it on its way are the spring, and
// none is a part that took its place at once, which is what a page does where the person asks for less motion (Emulate).

// Box is where an element was in one frame, in CSS pixels of the window, and how it looked.
type Box struct {
	// Element tells the elements of a selector apart: the number that the recorder gave the element, which is the same in every frame
	// that has it. A selector that picks another element once the page made one anew (a step of a sheet that is made as it changes)
	// has another number.
	Element int     `json:"el"`
	Top     float64 `json:"top"`
	Left    float64 `json:"left"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	// Opacity is the opacity of the element in the frame, which an animation of it changes.
	Opacity float64 `json:"opacity"`
	// Running are the names of the animations that run on the element, and the properties of its transitions, in the frame.
	Running []string `json:"running"`
}

// Frame is one frame that the page drew while the recorder watched.
type Frame struct {
	// At is the time of the frame in milliseconds since the first one that the recorder saw.
	At float64 `json:"t"`
	// Boxes are the boxes of the first element that each selector picks in the frame, none for a selector that picks nothing.
	Boxes map[string]Box `json:"boxes"`
	// Active is how many animations and transitions run on the page in the frame, whatever they run on.
	Active int `json:"active"`
}

// A Recording is the frames that the page drew, in their order.
type Recording []Frame

// The recorder that is in the page, which the next one stops: it reads the boxes at the start of every frame, before the page draws it,
// so that what it reads is what the frame shows.
const recorderScript = `(() => {
	if (window.__vfoxRecorder) window.__vfoxRecorder.running = false;
	const selectors = %s;
	const numbers = new WeakMap();
	let count = 0;
	const numberOf = (element) => {
		if (!numbers.has(element)) numbers.set(element, ++count);
		return numbers.get(element);
	};
	const recorder = { running: true, frames: [], start: null };
	window.__vfoxRecorder = recorder;
	const read = (now) => {
		if (!recorder.running) return;
		if (recorder.start === null) recorder.start = now;
		const boxes = {};
		for (const selector of selectors) {
			const element = document.querySelector(selector);
			if (!element) continue;
			const rect = element.getBoundingClientRect();
			boxes[selector] = {
				el: numberOf(element), top: rect.top, left: rect.left, width: rect.width, height: rect.height,
				opacity: Number(getComputedStyle(element).opacity),
				running: element.getAnimations().map((one) => one.animationName ?? one.transitionProperty ?? ""),
			};
		}
		const active = document.getAnimations().filter((one) => one.playState === "running").length;
		recorder.frames.push({ t: now - recorder.start, boxes, active });
		requestAnimationFrame(read);
	};
	requestAnimationFrame(read);
})()`

// stopScript ends the recorder of the page and gives its frames.
const stopScript = `(() => {
	const recorder = window.__vfoxRecorder;
	if (!recorder) return "[]";
	recorder.running = false;
	return JSON.stringify(recorder.frames);
})()`

// peekScript says what the recorder of the page has read so far, and leaves it going: how many frames it has, and in how many of the last
// of them, in a row, the page ran no more animations than it did in the first, which is what Recording.Idle asks of the last.
const peekScript = `(() => {
	const recorder = window.__vfoxRecorder;
	if (!recorder) return "";
	const frames = recorder.frames;
	let calm = 0;
	while (calm < frames.length && frames[frames.length - 1 - calm].active <= frames[0].active) calm++;
	return JSON.stringify({ frames: frames.length, calm });
})()`

// A Recorder is the recorder that watches a page.
type Recorder struct{ tab context.Context }

// watched is what a Recorder has read of its page so far.
type watched struct {
	// Frames is how many frames it has read.
	Frames int `json:"frames"`
	// Calm is in how many of the last of them, in a row, the page ran no more animations than it did in the first: the frames in which it
	// was at rest, as Recording.Idle takes a page to be.
	Calm int `json:"calm"`
}

// Record starts watching the elements that the selectors pick (the first that each picks, in each frame), and returns at once: the
// page is watched until Stop. The recorder of the page that was started before is stopped.
func Record(tab context.Context, selectors ...string) (*Recorder, error) {
	list, err := json.Marshal(selectors)
	if err != nil {
		return nil, err
	}
	if _, err := chromedp.Run(tab, chromedp.Evaluate[chromedp.Void](fmt.Sprintf(recorderScript, list))); err != nil {
		return nil, fmt.Errorf("starting to watch %s: %w", strings.Join(selectors, ", "), err)
	}
	return &Recorder{tab: tab}, nil
}

// peek reads what the recorder has seen of the page so far, and leaves it going: a check that waits for the page to come to rest reads it
// until the page has, and takes the recording after that (Stop), where a wait of a time that the check made up would end too soon on a
// computer that is busy and too late on one that is not.
func (r *Recorder) peek() (watched, error) {
	text, err := chromedp.Run(r.tab, chromedp.Evaluate[string](peekScript))
	if err != nil {
		return watched{}, fmt.Errorf("reading what the page has drawn so far: %w", err)
	}
	if text == "" {
		return watched{}, fmt.Errorf("reading what the page has drawn so far: no recorder watches it")
	}
	var seen watched
	if err := json.Unmarshal([]byte(text), &seen); err != nil {
		return watched{}, fmt.Errorf("reading what the page has drawn so far: %w", err)
	}
	return seen, nil
}

// Stop ends the watching and gives the frames that the page drew since Record.
func (r *Recorder) Stop() (Recording, error) {
	frames, err := chromedp.Run(r.tab, chromedp.Evaluate[string](stopScript))
	if err != nil {
		return nil, fmt.Errorf("reading what the page drew: %w", err)
	}
	var recording Recording
	if err := json.Unmarshal([]byte(frames), &recording); err != nil {
		return nil, fmt.Errorf("reading what the page drew: %w", err)
	}
	return recording, nil
}

// Emulate has the page ask for less motion, as the system of a person may (the media feature prefers-reduced-motion), alongside the
// colour scheme that it prefers, which setting the media of a page does not leave as it was: the scheme is "light" or "dark". The
// page is not loaded again: what it asks the browser (matchMedia) and its style sheets follow. A call with reduce false has it ask
// for no less.
func Emulate(tab context.Context, scheme string, reduce bool) error {
	motion := "no-preference"
	if reduce {
		motion = "reduce"
	}
	params := emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{
		{Name: "prefers-color-scheme", Value: scheme}, {Name: "prefers-reduced-motion", Value: motion},
	}}
	if _, err := chromedp.Call(tab, emulation.SetEmulatedMedia, params); err != nil {
		return fmt.Errorf("making the browser prefer %s motion: %w", motion, err)
	}
	return nil
}

// Series is a number that a recording read of one element, in each frame that had it.
type Series []float64

// Left, Top, Width, Height and Opacity are what a series is made of.
var (
	Left    = func(b Box) float64 { return b.Left }
	Top     = func(b Box) float64 { return b.Top }
	Width   = func(b Box) float64 { return b.Width }
	Height  = func(b Box) float64 { return b.Height }
	Opacity = func(b Box) float64 { return b.Opacity }
)

// last is the number of the element that the selector picked last, and whether it picked any.
func (r Recording) last(selector string) (int, bool) {
	for i := len(r) - 1; i >= 0; i-- {
		if box, ok := r[i].Boxes[selector]; ok {
			return box.Element, true
		}
	}
	return 0, false
}

// Idle says why the page was not at rest where the recording ended, or nothing where it was: it ran more animations in its last
// frame than in its first, so that what the action started did not end (a part that goes on moving, or asks for frames, when it has
// come to its place).
func (r Recording) Idle() error {
	if len(r) == 0 {
		return fmt.Errorf("the page drew no frame")
	}
	if first, last := r[0].Active, r[len(r)-1].Active; last > first { //nolint:gosec // An empty recording returned above.
		return fmt.Errorf("the page still runs %d animations in its last frame, where it ran %d in its first", last, first)
	}
	return nil
}

// Of is the number that measure reads of the element that the selector picked last, in each frame that had that element: the way
// that it came and went, from the first frame that showed it. An element that the page replaced by another one is followed no
// more, and the elements before it are not: a part that is made anew as it changes is seen in its own frames.
func (r Recording) Of(selector string, measure func(Box) float64) Series {
	element, ok := r.last(selector)
	if !ok {
		return nil
	}
	var series Series
	for _, frame := range r {
		if box, ok := frame.Boxes[selector]; ok && box.Element == element {
			series = append(series, measure(box))
		}
	}
	return series
}

// Ran are the names of the animations and the transitions that ran on the element that the selector picked last, in any frame: the
// names that the style sheet gave them, so that a check can say which spring moved what.
func (r Recording) Ran(selector string) []string {
	element, ok := r.last(selector)
	if !ok {
		return nil
	}
	var names []string
	for _, frame := range r {
		if box, ok := frame.Boxes[selector]; ok && box.Element == element {
			for _, name := range box.Running {
				if !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}
	}
	slices.Sort(names)
	return names
}

// Trace is the numbers of the frames in which the number moved, for the one who reads what a recording saw: the first, each that
// differs from the one before it by more than the tolerance, and the last.
func (s Series) Trace(tolerance float64) Series {
	var trace Series
	for i, value := range s {
		if i == 0 || i == len(s)-1 || math.Abs(value-s[i-1]) > tolerance { //nolint:gosec // i is above 0 here.
			trace = append(trace, value)
		}
	}
	return trace
}

// Way is how a number went over the frames of a recording, from the first frame that had its element to the last.
type Way struct {
	// From and To are the number in the first frame that had the element and in the last: where it was seen to come from, and where it ended.
	From, To float64
	// Frames is the number of frames that had the element.
	Frames int
	// Between is in how many frames the number was between From and To, by more than the tolerance of the way: the frames that saw
	// the element on its way.
	Between int
	// Back is in how many frames the number went back toward From, by more than the tolerance, before it first came to its end: a
	// stutter on the way. What a spring that overshoots does after it came to its end, going back to rest, is not one.
	Back int
	// Past is how far it went past To in the direction that it was going, which a spring that overshoots does.
	Past float64
}

// Way is how the series went. A number that changes by less than tolerance from one frame to the next is as it was, which the
// rounding of the layout makes of a part that stands still.
func (s Series) Way(tolerance float64) Way {
	way := Way{Frames: len(s)}
	if len(s) == 0 {
		return way
	}
	way.From, way.To = s[0], s[len(s)-1]
	direction := 1.0
	if way.To < way.From {
		direction = -1
	}
	low, high := math.Min(way.From, way.To), math.Max(way.From, way.To)
	arrived := false
	for i, value := range s {
		if value > low+tolerance && value < high-tolerance {
			way.Between++
		}
		over := (value - way.To) * direction
		if over > way.Past {
			way.Past = over
		}
		if over >= -tolerance {
			arrived = true
		}
		if !arrived && i > 0 && (value-s[i-1])*direction < -tolerance { //nolint:gosec // i is above 0 here.
			way.Back++
		}
	}
	return way
}

// Eased says why the way is not that of a number that a spring took from where it was to where it came to rest, or nothing where it
// is: it began at least far from its end, at least between frames saw it between its places, it did not go back on its way, and it went
// past its end by no more than past (a spring of the springs that overshoot does a little).
func (w Way) Eased(far float64, between int, past float64) error {
	switch {
	case w.Frames == 0:
		return fmt.Errorf("the element was in no frame")
	case math.Abs(w.To-w.From) < far:
		return fmt.Errorf("it began %.1f from its end (%.1f, then %.1f), want at least %.1f", math.Abs(w.To-w.From), w.From, w.To, far)
	case w.Between < between:
		return fmt.Errorf("the frames saw it between its places in %d of %d frames (%.1f, then %.1f), want %d", w.Between, w.Frames, w.From, w.To, between)
	case w.Back > 0:
		return fmt.Errorf("it went back in %d frames on its way from %.1f to %.1f", w.Back, w.From, w.To)
	case w.Past > past:
		return fmt.Errorf("it went %.1f past its end, %.1f, want %.1f at most", w.Past, w.To, past)
	}
	return nil
}

// Jumped says why the way is not that of a number that took its place at once, which is what a page does that moves nothing, or
// nothing where it asks for less: no frame saw it between where it began and where it ended.
func (w Way) Jumped() error {
	switch {
	case w.Frames == 0:
		return fmt.Errorf("the element was in no frame")
	case w.Between > 0:
		return fmt.Errorf("the frames saw it between its places in %d of %d frames (%.1f, then %.1f), want none", w.Between, w.Frames, w.From, w.To)
	}
	return nil
}
