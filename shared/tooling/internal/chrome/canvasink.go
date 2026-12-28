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

	"github.com/chromedp/chromedp"
)

// What a canvas holds. The pictures of the web interface draw on canvases in the colours of their page, which they read from its
// style (mygo/web/src/color.ts), and a page whose colours were read wrongly draws all of them in black: the canvas has a size, its
// pictures run, ask for frames and rest as the policy says, and every check that counts those passes over a picture that is a black
// patch. What tells it is the pixels: a picture drawn in the colours of its theme has some that have a colour.
//
// Not the pixels that are not black: a picture that is drawn in black still has grey ones, which it mixes with white (the body of a
// node of the map is the colour of its container mixed with white by two fifths: with a container that is black it is rgb(102, 102,
// 102)). A pixel has a colour where its channels differ.

// The pixels that count as ink: those that are opaque enough to be seen (the alpha of a pixel, from 0 to 255), and, of those, the
// ones that have a colour: the brightest channel is over the darkest by at least inkTint (from 0 to 255; black, grey and white are
// not over it at all, the darkest surface of the dark theme, rgb(25, 18, 12), is by 13, and the shapes and the words of a picture, whose
// colours are those of the page, by much more).
const (
	inkAlpha = 32
	inkTint  = 16
)

// MinTinted is how many pixels that have a colour a picture that is drawn in the colours of its page has at the least: a few shapes of
// it, and many times what a picture in black and grey has (none).
const MinTinted = 16

// Ink is what a canvas holds.
type Ink struct {
	// Width and Height are the size of the canvas, in pixels: a canvas that has none holds nothing.
	Width, Height int
	// Painted is how many of its pixels were drawn on (they are not transparent), Tinted how many of those have a colour (they are
	// not black, grey or white), and Colours how many colours the painted ones have, each channel taken in steps of 32 so that the
	// blended edge of a shape does not count for many.
	Painted, Tinted, Colours int
}

// canvasInkScript reads the pixels of the canvas that a selector picks, and says what it holds as JSON; it says "" where the page has
// no such canvas, and "unreadable" where the canvas does not draw in two dimensions or the browser does not give its pixels.
const canvasInkScript = `((selector, alpha, tint) => {
	const canvas = document.querySelector(selector);
	if (!(canvas instanceof HTMLCanvasElement)) return "";
	const ink = { width: canvas.width, height: canvas.height, painted: 0, tinted: 0, colours: 0 };
	if (ink.width > 0 && ink.height > 0) {
		let data;
		try {
			data = canvas.getContext("2d").getImageData(0, 0, ink.width, ink.height).data;
		} catch (error) {
			return "unreadable";
		}
		const seen = new Set();
		for (let at = 0; at < data.length; at += 4) {
			if (data[at + 3] < alpha) continue;
			ink.painted++;
			if (Math.max(data[at], data[at + 1], data[at + 2]) - Math.min(data[at], data[at + 1], data[at + 2]) >= tint) ink.tinted++;
			seen.add(((data[at] >> 5) << 6) | ((data[at + 1] >> 5) << 3) | (data[at + 2] >> 5));
		}
		ink.colours = seen.size;
	}
	return JSON.stringify(ink);
})`

// CanvasInk reads the pixels of the canvas that the selector picks (the first, if it picks several), and says what they hold. A page
// that has no such canvas, and a canvas that does not give its pixels, are errors, and not a canvas with nothing on it.
func CanvasInk(tab context.Context, selector string) (Ink, error) {
	text, err := chromedp.Run(tab, chromedp.Evaluate[string](fmt.Sprintf("%s(%q, %d, %d)", canvasInkScript, selector, inkAlpha, inkTint)))
	if err != nil {
		return Ink{}, fmt.Errorf("reading the pixels of %s: %w", selector, err)
	}
	return parseInk(selector, text)
}

// parseInk reads what canvasInkScript says of the canvas that the selector picked.
func parseInk(selector, text string) (Ink, error) {
	switch text {
	case "":
		return Ink{}, fmt.Errorf("the page has no canvas at %s", selector)
	case "unreadable":
		return Ink{}, fmt.Errorf("the canvas at %s does not give its pixels: it is not a canvas that is drawn on in two dimensions", selector)
	}
	var read struct {
		Width, Height, Painted, Tinted, Colours int
	}
	if err := json.Unmarshal([]byte(text), &read); err != nil {
		return Ink{}, fmt.Errorf("reading the pixels of %s: %w", selector, err)
	}
	return Ink{Width: read.Width, Height: read.Height, Painted: read.Painted, Tinted: read.Tinted, Colours: read.Colours}, nil
}

// inkPoll is how often WaitColourful reads the canvas.
const inkPoll = 100 * time.Millisecond

// WaitColourful reads the canvas that the selector picks until it holds a picture in colours (Colourful), and gives what it held then.
// A picture is not in them at once: it comes in over its entrance, and the first frame of it has a few shapes on it, or none. It waits
// for within at the most; a canvas that does not hold a picture in colours by then is an error that says what it held, as Colourful
// does, and the time that it was waited for. A canvas that the page does not have is an error at once. what names the picture in the
// message.
func WaitColourful(tab context.Context, selector, what string, within time.Duration) (Ink, error) {
	began := time.Now()
	for {
		ink, err := CanvasInk(tab, selector)
		if err != nil {
			return ink, err
		}
		failure := ink.Colourful(what)
		if failure == nil {
			return ink, nil
		}
		if time.Since(began) >= within {
			return ink, fmt.Errorf("%w, %.1f s after it was first read", failure, within.Seconds())
		}
		if err := sleep(tab, min(inkPoll, within-time.Since(began))); err != nil {
			return ink, err
		}
	}
}

// Grey says whether the canvas holds a drawing and none of it has a colour: all black, or black and grey, which is what a picture looks
// like that read the colours of its page wrongly.
func (i Ink) Grey() bool { return i.Painted > 0 && i.Tinted == 0 }

// Colourful fails unless the canvas holds a picture in colours: one with nothing on it, one that is black and grey, and one that has hardly
// a pixel that has a colour, each say what they are. what names the picture in the message.
func (i Ink) Colourful(what string) error {
	switch {
	case i.Painted == 0:
		return fmt.Errorf("%s has nothing drawn on it (its canvas is %d by %d pixels)", what, i.Width, i.Height)
	case i.Grey():
		return fmt.Errorf("%s is drawn in black and grey: none of its %d painted pixels has a colour (the colours of its page were read as black)", what, i.Painted)
	case i.Tinted < MinTinted:
		return fmt.Errorf("%s is drawn in black and grey but for %d of its %d painted pixels, where a picture in the colours of its page has at least %d",
			what, i.Tinted, i.Painted, MinTinted)
	}
	return nil
}

// String says what the canvas holds, for a report.
func (i Ink) String() string {
	return fmt.Sprintf("%d by %d pixels, %d painted, %d of them with a colour, in %d colours", i.Width, i.Height, i.Painted, i.Tinted, i.Colours)
}
