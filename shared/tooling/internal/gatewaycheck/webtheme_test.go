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
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The flow of the theme looks for the key, the control and the words that the sources of the page give them.
func TestTheThemeFlowLooksForWhatTheSourcesOfThePageHave(t *testing.T) {
	sources := webSources(t)
	for _, word := range []string{
		// Where the browser keeps the choice, which is no key for the system's, and the choices that it keeps.
		`const THEME_KEY = "` + themeKey + `";`,
		`if (value === "system") localStorage.removeItem(key);`,
		`const THEMES = ["system", "light", "dark"] as const;`,
		// The control of the settings, whose buttons say the choices.
		`segment("` + strings.TrimPrefix(themeSegment, "#") + `"`,
		// The map has the canvas that the flow reads, in the element that has the identifier.
		`<vfox-atlas id="` + strings.TrimPrefix(mapPicture, "#") + `"`,
		// What ends the fade, and tells the flow that the pictures read the colours that it ended at.
		`root.style.transition = before;`,
	} {
		if !strings.Contains(sources, word) {
			t.Errorf("the flow of the theme looks for %q, which the sources of the web interface do not have", word)
		}
	}
}

// The buttons of the choice of the theme say what the catalogue of English says, and the flow presses them by it.
func TestTheThemeFlowPressesTheButtonsByTheWordsOfTheCatalogue(t *testing.T) {
	catalog := repository(t, "mygo", "web", "src", "i18n-en.ts")
	entry := func(key string) string {
		found := regexp.MustCompile(`(?m)^\s*` + key + `: "([^"]*)",$`).FindSubmatch(catalog)
		if found == nil {
			t.Fatalf("no %s in the catalogue", key)
		}
		return string(found[1])
	}
	for kept, key := range map[string]string{"": "themeSystem", "light": "themeLight", "dark": "themeDark"} {
		if said := entry(key); said != themeLabels[kept] {
			t.Errorf("the button of the choice %q says %q in English, and the flow looks for %q", kept, said, themeLabels[kept])
		}
	}
	if len(themeLabels) != 3 {
		t.Errorf("the flow knows %d choices of the theme, and the page has three", len(themeLabels))
	}
}

// The flow is one of those of the web check, run after the pair and the first installation, before the census, and before the flows that
// leave what the census opens.
func TestTheThemeFlowIsOneOfTheFlowsOfTheWebCheck(t *testing.T) {
	source, err := os.ReadFile("web.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	flow := strings.Index(text, `"flow-theme"`)
	install := strings.Index(text, `"flow-install"`)
	groups := strings.Index(text, `"flow-groups"`)
	census := strings.Index(text, `w.doing("take the census of the pages")`)
	if flow < 0 || install < 0 || groups < 0 || census < 0 || flow < install || flow > groups || groups > census {
		t.Errorf("the flow of the theme is at %d in web.go, which is not between the installation (%d) and the groups (%d), before the census (%d)", flow, install, groups, census)
	}
	if !strings.Contains(text, "return w.theme(tab)") {
		t.Error("the flow named flow-theme does not run w.theme")
	}
}

// fakeInterface is the interface as far as the flow of the theme looks at it, with the parts of it that bring the black about: a page
// that makes the colours of its roles colours that the browser knows when a theme is first chosen (as theme-fade.ts does), a picture on a
// canvas that reads them from the style of the page as it is shown, with the reader that the page is given (`hex`, which reads the
// notation of the style sheet only, as the reader of the interface did, and `rgb`, which reads what the browser says of a known colour),
// that is released while the settings are shown and comes in over its entrance, and the control that chooses the theme.
// The picture mixes the container of the node with white, as the map does: where the colours are read as black it has greys, which are no colours.
const fakeInterface = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>the interface</title><link rel="icon" href="data:,">
<style>
:root[data-theme=light] { --m3-surface: #fff8f5; --m3-primary: #88521c; --m3-primary-container: #ffdcbe; --m3-on-surface: #221a14; }
:root[data-theme=dark] { --m3-surface: #19120c; --m3-primary: #ffb779; --m3-primary-container: #6c3b00; --m3-on-surface: #efe0d6; }
body { margin: 0; background: var(--m3-surface); color: var(--m3-on-surface); }
.page { display: none; }
.page.active { display: block; }
vfox-atlas { display: block; width: 240px; height: 120px; }
</style></head><body>
<div id="pages">
	<section class="page" id="page-overview"><vfox-atlas id="atlas"></vfox-atlas></section>
	<section class="page" id="page-settings"><div id="themeSeg" role="group">
		<button type="button" data-choice="system">System</button><button type="button" data-choice="light">Light</button><button type="button" data-choice="dark">Dark</button>
	</div></section>
</div>
<script>
const KEY = "vfox-plus-theme";
const ROLES = ["--m3-surface", "--m3-primary", "--m3-primary-container", "--m3-on-surface"];
const root = document.documentElement;
const dark = matchMedia("(prefers-color-scheme: dark)");
const hex = (text) => {
	const found = /^#([0-9a-f]{6})$/i.exec(text.trim());
	return found ? [0, 2, 4].map((at) => parseInt(found[1].slice(at, at + 2), 16)) : [0, 0, 0];
};
const READERS = {
	hex,
	rgb: (text) => {
		const found = /^rgb\((\d+(?:\.\d+)?), (\d+(?:\.\d+)?), (\d+(?:\.\d+)?)\)$/.exec(text.trim());
		return found ? found.slice(1).map((one) => Math.round(Number(one))) : hex(text);
	},
};
const read = READERS["{{reader}}"];
let choice = "system";
try { const kept = localStorage.getItem(KEY); if (kept === "light" || kept === "dark") choice = kept; } catch {}
const listeners = [];

// The fade of theme-fade.ts: the roles become colours that the browser knows, once, and move for a moment.
let known = false;
let ending = 0;
function fade(change, settled) {
	if (!known) {
		for (const name of ROLES) CSS.registerProperty({ name, syntax: "<color>", inherits: true, initialValue: "transparent" });
		known = true;
	}
	root.style.transition = ROLES.map((name) => name + " 400ms linear").join(",");
	change();
	clearTimeout(ending);
	ending = setTimeout(() => { root.style.transition = ""; settled(); }, 450);
}
function paint() {
	root.dataset.theme = choice === "system" ? (dark.matches ? "dark" : "light") : choice;
	for (const listener of listeners) listener();
}
function choose(value) {
	choice = value;
	if (value === "system") localStorage.removeItem(KEY); else localStorage.setItem(KEY, value);
	paint();
}
for (const button of document.querySelectorAll("#themeSeg button")) {
	button.addEventListener("click", () => fade(() => choose(button.dataset.choice), () => choose(button.dataset.choice)));
}

// The map: a canvas that is released while the page is not shown, reads its colours at its first frame, and has its shapes after 300 ms.
const canvas = document.createElement("canvas");
document.getElementById("atlas").prepend(canvas);
let palette = null;
let shown = false;
let began = 0;
let frame = 0;
const invalidate = () => { cancelAnimationFrame(frame); frame = requestAnimationFrame(tick); };
listeners.push(() => { palette = null; if (shown) invalidate(); });
function tick() {
	frame = 0;
	if (!shown) return;
	canvas.width = 240;
	canvas.height = 120;
	if (!palette) {
		const style = getComputedStyle(root);
		palette = Object.fromEntries(ROLES.map((name) => [name, read(style.getPropertyValue(name))]));
	}
	const paint = (colour) => "rgb(" + colour.join(",") + ")";
	const mix = (colour, other, share) => colour.map((value, at) => Math.round(value * (1 - share) + other[at] * share));
	const ctx = canvas.getContext("2d");
	ctx.fillStyle = paint(palette["--m3-surface"]);
	ctx.fillRect(0, 0, 240, 120);
	if (performance.now() - began < 300) return invalidate();
	ctx.fillStyle = paint(mix(palette["--m3-primary-container"], [255, 255, 255], 0.4));
	ctx.fillRect(20, 20, 80, 50);
	ctx.fillStyle = paint(palette["--m3-primary"]);
	ctx.beginPath();
	ctx.arc(170, 60, 30, 0, 7);
	ctx.fill();
	ctx.fillStyle = paint(palette["--m3-on-surface"]);
	ctx.fillRect(20, 90, 120, 6);
}
function route() {
	const page = location.hash.replace(/^#\/?/, "") || "overview";
	for (const section of document.querySelectorAll("#pages > .page")) section.classList.toggle("active", section.id === "page-" + page);
	if (page === "overview" && !shown) {
		shown = true;
		began = performance.now();
		palette = null;
		invalidate();
	} else if (page !== "overview" && shown) {
		shown = false;
		cancelAnimationFrame(frame);
		canvas.width = 0;
		canvas.height = 0;
	}
}
addEventListener("hashchange", route);
paint();
route();
</script></body></html>`

// theThemeFlowOn runs the flow of the theme on the page of the interface that reads its colours with the reader, in a browser whose
// storage has what it keeps of the theme (kept, "" for none), and gives the error that it ends with and what the browser keeps then.
func theThemeFlowOn(t *testing.T, reader, kept string) (err error, keptAfter string) {
	t.Helper()
	var current atomic.Value
	current.Store(reader)
	tab, base := browserFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(strings.ReplaceAll(fakeInterface, "{{reader}}", current.Load().(string))))
	}))
	// A map that stays black is waited for as long as it may be, which the test does not have to wait out.
	wait := themeInkWait
	themeInkWait = 1500 * time.Millisecond
	t.Cleanup(func() { themeInkWait = wait })
	// The tab is on a page of the origin, as the tab of the web check is on one of the gateway: it has storage to keep the choice in.
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	if kept != "" {
		if _, err := chromedp.Run(tab, chromedp.Evaluate[bool](fmt.Sprintf(`localStorage.setItem(%q, %q); true`, themeKey, kept))); err != nil {
			t.Fatal(err)
		}
	}
	w := &webCheck{base: base, output: t.TempDir()}
	err = w.theme(tab)
	keptAfter, readErr := chromedp.Run(tab, chromedp.Evaluate[string](fmt.Sprintf(`localStorage.getItem(%q) ?? ""`, themeKey)))
	if readErr != nil {
		t.Fatal(readErr)
	}
	return err, keptAfter
}

// The map is held to its colours after the theme was chosen: a page that reads the colours as the browser says them once it knows them
// passes, in the theme that the browser has at first or in the one that it kept, and one whose reader takes only the hex of the style sheet
// (every colour of the picture black, and its greys no colours) does not, and says when. Both leave the browser what it kept.
func TestTheThemeFlowSeesTheMapDrawnInBlackAfterTheThemeIsChosen(t *testing.T) {
	t.Run("a page that reads the colours as the browser says them", func(t *testing.T) {
		if err, kept := theThemeFlowOn(t, "rgb", ""); err != nil || kept != "" {
			t.Errorf("the flow fails on a page whose map keeps its colours: %v (the browser keeps %q afterwards, and kept none)", err, kept)
		}
	})
	t.Run("a page that reads the colours as the browser says them, in the theme that the browser kept", func(t *testing.T) {
		if err, kept := theThemeFlowOn(t, "rgb", "light"); err != nil || kept != "light" {
			t.Errorf("the flow fails on a page whose map keeps its colours: %v (the browser keeps %q afterwards, and kept light)", err, kept)
		}
	})
	t.Run("a page that reads only the hex of its style sheet", func(t *testing.T) {
		err, kept := theThemeFlowOn(t, "hex", "")
		if err == nil {
			t.Fatal("the flow passes a map that is black once the dark theme is chosen")
		}
		for _, want := range []string{
			// It is the map after the dark theme was chosen, and it is black and grey: the first read, before the colours were made known,
			// was a map in colours.
			"the map of what is in use after the dark theme was chosen is drawn in black and grey: none of its 28800 painted pixels has a colour",
			"the colours of its page were read as black",
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the flow fails with\n%v\nwant it to say %q", err, want)
			}
		}
		// The choice that the page was left with is not the one that the browser kept.
		if kept != "" {
			t.Errorf("the flow that failed left the browser keeping %q, where it kept none", kept)
		}
	})
}
