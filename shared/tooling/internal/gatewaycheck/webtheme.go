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
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
)

// What the pictures of the web interface are drawn in once a person has chosen the other theme in the settings, which the other flows do
// not do: they open the page in the scheme that the browser prefers (w.load), and the page never changes its theme while it is open.
// A person does. The first choice of the theme makes every colour of the page a colour that the browser knows, so that it fades
// (mygo/web/src/theme-fade.ts: CSS.registerProperty), and from then on the browser gives the colours back as `rgb(136, 82, 28)` and no longer
// as the `#88521c` that the style sheet writes. The pictures read their colours from the page (mygo/web/src/color.ts: readPalette), and a
// reader that took only the hex read black, in every picture and every part that draws on a canvas, until the page was loaded again: they
// ran, asked for frames and rested as the policy says, and every check that counted those passed over the black patch that was the map.
// What tells it is the pixels (chrome.CanvasInk), which this flow reads: the map in the colours of its page before the choice, after the
// dark theme is chosen, and after the choice that was there before is made again, each time on a frame that the picture drew after the
// colours had faded (it is released while the settings are shown, and draws anew where it is shown again).

const (
	// themeKey is where the web interface keeps the theme that a person chose for the browser (mygo/web/src/theme.ts: THEME_KEY): the choice of
	// the system is no key at all.
	themeKey = "vfox-plus-theme"
	// themeSegment is the choice of the theme in the settings, whose buttons are named in the catalogue (themeSystem, themeLight, themeDark).
	themeSegment = "#themeSeg"
	// mapCanvas is the canvas that the map of what is in use is drawn on.
	mapCanvas = mapPicture + " canvas"
)

// themeLabels are the words on the buttons that choose the theme (the entries themeSystem, themeLight and themeDark of the catalogue in English),
// by what the browser keeps of the choice.
var themeLabels = map[string]string{"": "System", "light": "Light", "dark": "Dark"}

// themeInkWait is how long the map has, from the frame that it begins in, to be drawn in the colours of its page: it comes in over its
// entrance, and a computer that is busy draws it slowly. A map that is black stays black for as long as this, which a run that fails pays.
var themeInkWait = 6 * time.Second

// theme chooses the dark theme in the settings and the choice that the browser kept, as a person does, and holds the map of the overview to
// being drawn in the colours of its page at each of the three times. The browser keeps the choice that it kept at first, whichever line
// ends the flow, so that the flows after it load their pages as they did before.
func (w *webCheck) theme(tab context.Context) (err error) {
	p := w.pages(tab)
	if err := w.load(tab, "overview", "en", false); err != nil {
		return err
	}
	kept, err := evaluate[string](p, fmt.Sprintf(`localStorage.getItem(%q) ?? ""`, themeKey))
	if err != nil {
		return fmt.Errorf("reading the theme that the browser keeps: %w", err)
	}
	// What the page does with a key that is none of the choices: it takes the system's.
	if _, known := themeLabels[kept]; !known {
		kept = ""
	}
	defer func() {
		put := fmt.Sprintf(`localStorage.removeItem(%q)`, themeKey)
		if kept != "" {
			put = fmt.Sprintf(`localStorage.setItem(%q, %q)`, themeKey, kept)
		}
		if restored := p.script(put)(); restored != nil && err == nil {
			err = fmt.Errorf("putting the theme that the browser kept back: %w", restored)
		}
	}()
	// The page of the flow prefers the light scheme (w.load), which is what the choice of the system shows.
	before := kept
	if before == "" {
		before = "light"
	}

	if err := w.mapInColours(tab, "in the "+before+" theme, as the page shows it"); err != nil {
		return err
	}
	if err := w.choose(tab, themeLabels["dark"], "dark"); err != nil {
		return err
	}
	if err := w.mapInColours(tab, "after the dark theme was chosen"); err != nil {
		return err
	}
	if err := w.choose(tab, themeLabels[kept], before); err != nil {
		return err
	}
	return w.mapInColours(tab, "after the "+before+" theme was chosen again")
}

// choose goes to the settings, presses the button that has the label in the choice of the theme, waits for the colours of the page to fade
// into those of the theme that the page shows then (a fade that is under way has the transition on the root of the page, which is taken away
// as it ends, and then the pictures read the colours that it ended at), and goes back to the overview.
func (w *webCheck) choose(tab context.Context, label, shown string) error {
	p := w.pages(tab)
	return p.run(
		p.script(`location.hash = "#/settings"`),
		p.sees("the choice of the theme in the settings", `!!document.getElementById("themeSeg")`),
		p.tap("choose the theme "+strings.ToLower(label), themeSegment, label),
		p.until(fmt.Sprintf("the colours of the page to fade into those of the %s theme", shown),
			fmt.Sprintf(`document.documentElement.dataset.theme === %q && document.documentElement.style.transition === ""`, shown)),
		p.script(`location.hash = "#/overview"`),
		p.until("the overview", settled("overview")+" && "+overviewReady),
	)
}

// mapInColours waits for the map of the overview to draw a frame, and for it to be drawn in the colours of its page: when says when, in the
// words that fail the flow. The map was released while the settings were shown, and draws anew where the overview is shown again, so that
// the frame is one that was drawn after the colours changed, and not what the canvas held before.
func (w *webCheck) mapInColours(tab context.Context, when string) error {
	what := mapName + " " + when
	if err := w.waitDrawn(tab, what, mapPicture, true); err != nil {
		return err
	}
	ink, err := chrome.WaitColourful(tab, mapCanvas, what, themeInkWait)
	if err != nil {
		return err
	}
	appsession.Report("%s: %v", what, ink)
	return nil
}
