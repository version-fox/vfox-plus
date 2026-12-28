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

package gatewaycheck

import (
	"context"
	"fmt"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
)

// What the pictures of the web interface do while nothing touches them, which `web-check` holds to the policy of awake on touch
// (docs/en/dev/design-system.md#awake-on-touch): the pictures of the overview ask the browser for frames as the page is shown, for a
// tail of 8 s after the pointer touched them, and for as long as it is over them; and then they rest, and the page asks for none. The map
// of what is in use is one of them, crowded or not: a frame of it costs the browser as little as one of theirs. A page that is hidden asks
// for none at all, and where the person asks for less motion nothing that touches the pictures has them move.
// What is read is the count of the calls of requestAnimationFrame of the page (chrome.CountFrames), in a tab of its own that counts them
// from before its first script runs, and what is done is what a person does: the pointer comes to a picture and goes, the window is
// minimised. The checks and their numbers are those of chrome.Awake, which has tests of its own on pages that keep the policy and
// pages that break it in one place (awakecheck_test.go in chrome).

// The pictures of the overview of the interface (mygo/web/src/pictures.ts): the map of what is in use, which the overview shows
// unless the person chose the list, and the picture of the installations, which it has once a task has ended.
const (
	mapPicture      = "#atlas"
	installsPicture = "#activity"
	mapName         = "the map of what is in use"
)

// drawn is a JavaScript expression that is true once the picture that the selector picks has drawn its first frame: its canvas has the
// size that it was drawn at (mygo/web/src/picture.ts gives it as a frame begins). The page says that it is ready a moment before that,
// when the picture is on it and has not been drawn, and the entrance of a picture begins in its first frame. A page that has no such
// picture is as drawn as it will be unless must says that the picture is to come.
func drawn(selector string, must bool) string {
	return fmt.Sprintf(`(() => { const picture = document.querySelector(%q); if (!picture) return %t; `+
		`const canvas = picture.querySelector("canvas"); return !!canvas && canvas.width > 0; })()`, selector, !must)
}

// waitDrawn waits for the picture that the selector picks to have drawn its first frame (drawn), on a busy computer too.
func (w *webCheck) waitDrawn(tab context.Context, what, selector string, must bool) error {
	p := w.pages(tab)
	return p.run(p.until(what+" to draw its first frame", drawn(selector, must)))
}

// The picture that a failed flow leaves of the tab that counted the frames, and how long the browser has to give it: a tab that has
// the page of the failure on it, which the picture that flow takes of the tab of the other flows does not.
const (
	awakeTabPicture = "flow-awake-tab"
	awakeTabWait    = 15 * time.Second
)

// keepTheTab keeps a picture of the tab that counted the frames when the flow failed (failed is its error). The picture that flow
// takes is of the tab that the flows go on in, which is on another page than the overview that failed here.
func (w *webCheck) keepTheTab(tab context.Context, failed error) {
	if failed == nil {
		return
	}
	ctx, cancel := context.WithTimeout(tab, awakeTabWait)
	defer cancel()
	w.picture(ctx, awakeTabPicture)
}

// awake holds the pictures of the overview to the policy: at rest, awake under the pointer, at rest again after their tail (or at once,
// where they have none), still while the tab is hidden and where the motion is reduced.
func (w *webCheck) awake(tab context.Context) (err error) {
	other, closeOther := chromedp.NewContext(tab)
	defer closeOther()
	// Before the tab closes, and after the check has shown it again and put the browser's settings back.
	defer func() { w.keepTheTab(other, err) }()
	if err := w.console.watch(other, "the tab that counts frames"); err != nil {
		return err
	}
	// The count has to be on before the page loads, which it counts from its first script.
	if err := chrome.CountFrames(other); err != nil {
		return err
	}
	// A page of the gateway first, where the page keeps its language: a tab begins on none, which has no storage to keep it in.
	if err := chromedp.Do(other, chromedp.Navigate(w.base+"/app")); err != nil {
		return fmt.Errorf("opening the interface in the tab that counts frames: %w", err)
	}
	defer func() {
		if reset := chrome.Emulate(other, "light", false); reset != nil && err == nil {
			err = reset
		}
	}()
	awake := chrome.WebAwake
	awake.Report = appsession.Report

	if err := w.load(other, "overview", "en", false); err != nil {
		return err
	}
	// The pictures are watched from the frame that they begin in, which the page does not wait for: it says that it is ready a moment
	// before, and a computer that is busy makes that moment long. What they do after that is what the policy holds them to.
	if err := w.waitDrawn(other, mapName, mapPicture, false); err != nil {
		return err
	}
	// The map drew its first frame a moment before this, which is a moment more for the pictures to rest in.
	shown := time.Now()
	touchMap, err := w.theMap(other, awake, shown)
	if err != nil {
		return fmt.Errorf("the map: %w", err)
	}
	// The pointer goes first, which leaves the page in the tail of the touch.
	if err := awake.Hidden(other, touchMap, false); err != nil {
		return fmt.Errorf("the map, with the tab hidden: %w", err)
	}
	installs, err := w.hasInstallsPicture(other)
	if err != nil {
		return err
	}
	if installs {
		if err := w.theInstalls(other, awake); err != nil {
			return fmt.Errorf("the picture of the installations: %w", err)
		}
	}

	// The browser is asked for less motion, and the page loads anew: nothing that touches its pictures has them move.
	if err := chrome.Emulate(other, "light", true); err != nil {
		return err
	}
	if err := chromedp.Do(other, chromedp.Reload()); err != nil {
		return fmt.Errorf("loading the page again with less motion: %w", err)
	}
	if err := w.pages(other).run(w.pages(other).until("the overview, with less motion", overviewReady)); err != nil {
		return err
	}
	// The pictures that were on the page are on it again, and drawn once, before one is touched: the page is ready a moment before that.
	if err := w.waitDrawn(other, mapName+", with less motion,", mapPicture, false); err != nil {
		return err
	}
	if installs {
		if err := w.waitDrawn(other, "the picture of the installations, with less motion,", installsPicture, true); err != nil {
			return err
		}
		if err := awake.Still(other, "the picture of the installations", installsPicture, nil); err != nil {
			return fmt.Errorf("the picture of the installations, with less motion: %w", err)
		}
	}
	if err := awake.Still(other, mapName, mapPicture, nil); err != nil {
		return fmt.Errorf("the map, with less motion: %w", err)
	}
	return nil
}

// theMap holds the map to the policy of the other pictures: the entrance and the tail of 8 s as the page is shown and touched, awake for as
// long as the pointer is over it, at rest after, and the same where it is crowded (it draws as few shapes as it can on a computer that
// has no graphics card, and the browser has one). It gives what touches the map awake, which the checks that follow use.
func (w *webCheck) theMap(tab context.Context, awake chrome.Awake, shown time.Time) (touch func() error, err error) {
	return func() error { return chrome.Pointer(tab, mapPicture) }, awake.Picture(tab, mapName, mapPicture, shown)
}

// hasInstallsPicture says whether the overview has the picture of the installations, which it has once a task has ended, as the first flow
// of the run leaves it. A run in which none has ended has no picture to hold to the policy.
func (w *webCheck) hasInstallsPicture(tab context.Context) (bool, error) {
	shown, err := chromedp.Run(tab, chromedp.Evaluate[bool](fmt.Sprintf(`!!document.querySelector(%q)`, installsPicture)))
	if err != nil {
		return false, err
	}
	if !shown {
		appsession.Report("the overview has no picture of the installations: no task has ended in this run")
	}
	return shown, nil
}

// theInstalls holds the picture of the installations to the policy of the pictures that have a tail: the page is at rest, as it was shown
// and touched, for the time that the map has already held it to it, and a hidden tab asks for no frame in the tail of a touch.
func (w *webCheck) theInstalls(tab context.Context, awake chrome.Awake) error {
	const name = "the picture of the installations"
	// The map has shown that the page asks for no frame at rest, for as long as the policy says: it is not watched as long again.
	shortly := awake
	shortly.Rest = 3 * time.Second
	if err := shortly.Picture(tab, name, installsPicture, time.Now()); err != nil {
		return err
	}
	return awake.Hidden(tab, func() error { return chrome.Pointer(tab, installsPicture) }, false)
}
