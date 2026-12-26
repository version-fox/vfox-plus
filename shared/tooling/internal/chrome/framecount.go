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

	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// How many frames a page asks for. The pictures of the web interface are awake on touch (docs/en/dev/design-system.md#awake-on-touch):
// they ask the browser for frames (requestAnimationFrame) while the pointer is over them, while something runs in them and for a
// tail after that, and for none at rest. A check of that counts the calls of requestAnimationFrame, which a script that wraps it
// does, installed before the page loads (CountFrames), so that the page takes the wrapper and not the function of the browser;
// it reads the count, waits as long as the case needs (three seconds for a picture that is to rest), and reads it again:
//
//	if err := chrome.CountFrames(tab); err != nil { ... }
//	chromedp.Run(tab, chromedp.Navigate(url))
//	// ... let the entrance and the tail go by (about ten seconds on the web), the pointer away from the pictures ...
//	before, _ := chrome.FramesAsked(tab)
//	time.Sleep(3 * time.Second)
//	after, _ := chrome.FramesAsked(tab)       // after == before: nothing asks for a frame at rest
//	chromedp.Run(tab, chromedp.MouseEvent(input.MouseMoved, x, y))
//	time.Sleep(time.Second)
//	moved, _ := chrome.FramesAsked(tab)       // moved - after >= 20: a picture under the pointer asks for them
//
// What it counts is every call of requestAnimationFrame of the page, whatever asks: a page that has another part moving counts that
// too, and so does a Recorder, which asks for a frame in each frame that it watches: count and record in different runs. A timer is
// not counted: a picture is drawn in a frame that it asked requestAnimationFrame for, and only waits for the time of its next one
// with a timer, which asks for that frame when it is over.

// frameCountScript wraps requestAnimationFrame of the page once, and counts the calls that the page makes and the callbacks that
// the browser runs. It is installed in every document that the tab loads, before the scripts of the page.
const frameCountScript = `(() => {
	if (window.__vfoxFrameCount) return;
	const count = { asked: 0, ran: 0 };
	window.__vfoxFrameCount = count;
	const original = window.requestAnimationFrame.bind(window);
	window.requestAnimationFrame = (callback) => {
		count.asked++;
		return original((now) => {
			count.ran++;
			callback(now);
		});
	};
})()`

// readFrameCountScript says how many frames the page asked for, and how many the browser gave it.
const readFrameCountScript = `(() => {
	const count = window.__vfoxFrameCount;
	return count ? JSON.stringify(count) : "";
})()`

// FrameCountScript is the script that counts the frames that a page asks for: it wraps requestAnimationFrame, and has to run before
// the scripts of the page do, as a script that the browser is told to evaluate on every new document does (CountFrames does that).
func FrameCountScript() string { return frameCountScript }

// CountFrames makes every page that the tab loads from now on count the frames that it asks for, from before its first script runs;
// a page that is loaded already is counted from now. Read the count with FramesAsked.
func CountFrames(tab context.Context) error {
	if _, err := chromedp.Call(tab, cdppage.AddScriptToEvaluateOnNewDocument, cdppage.AddScriptToEvaluateOnNewDocumentParams{Source: frameCountScript}); err != nil {
		return fmt.Errorf("counting the frames that the page asks for: %w", err)
	}
	// The page that is loaded already is counted from now.
	if _, err := chromedp.Run(tab, chromedp.Evaluate[chromedp.Void](frameCountScript)); err != nil {
		return fmt.Errorf("counting the frames that the page asks for: %w", err)
	}
	return nil
}

// FramesAsked is how many frames the page asked the browser for since it began to count, by calls of requestAnimationFrame.
// A page that does not count (CountFrames was not called before it loaded) is an error: the count of such a page would be 0,
// which says that it rests.
func FramesAsked(tab context.Context) (int, error) {
	counted, err := readFrames(tab)
	return counted.Asked, err
}

// FramesRan is how many of the frames that the page asked for the browser gave it: fewer while the tab is hidden, which draws none.
func FramesRan(tab context.Context) (int, error) {
	counted, err := readFrames(tab)
	return counted.Ran, err
}

// framesCounted is what the script of the page counts.
type framesCounted struct {
	Asked int `json:"asked"`
	Ran   int `json:"ran"`
}

func readFrames(tab context.Context) (framesCounted, error) {
	text, err := chromedp.Run(tab, chromedp.Evaluate[string](readFrameCountScript))
	if err != nil {
		return framesCounted{}, fmt.Errorf("reading the frames that the page asked for: %w", err)
	}
	return parseFrames(text)
}

// parseFrames reads what readFrameCountScript says.
func parseFrames(text string) (framesCounted, error) {
	if text == "" {
		return framesCounted{}, fmt.Errorf("the page counts no frames: CountFrames has to be called before it loads")
	}
	var counted framesCounted
	if err := json.Unmarshal([]byte(text), &counted); err != nil {
		return framesCounted{}, fmt.Errorf("reading the frames that the page asked for: %w", err)
	}
	return counted, nil
}
