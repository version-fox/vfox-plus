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
	"encoding/json"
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

func TestTheInkOfACanvasIsReadFromWhatThePageSaysOfIt(t *testing.T) {
	for _, c := range []struct {
		text string
		want Ink
	}{
		{`{"width":120,"height":60,"painted":7200,"tinted":900,"colours":3}`, Ink{Width: 120, Height: 60, Painted: 7200, Tinted: 900, Colours: 3}},
		{`{"width":0,"height":0,"painted":0,"tinted":0,"colours":0}`, Ink{}},
	} {
		if got, err := parseInk("#c", c.text); err != nil || got != c.want {
			t.Errorf("parseInk(%s) = %+v, %v, want %+v", c.text, got, err, c.want)
		}
	}
	for text, want := range map[string]string{
		"":           "the page has no canvas at #c",
		"unreadable": "does not give its pixels",
		"{":          "reading the pixels of #c",
	} {
		if _, err := parseInk("#c", text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parseInk(%q) says %v, want %q", text, err, want)
		}
	}
}

func TestACanvasIsColourfulWhereItIsPaintedInTheColoursOfItsPage(t *testing.T) {
	for _, c := range []struct {
		name string
		ink  Ink
		want string // what the failure says, "" for a canvas that passes
	}{
		{"a picture in colours", Ink{Width: 120, Height: 60, Painted: 7200, Tinted: 2400, Colours: 3}, ""},
		{"a picture of the dark theme, which has few shapes that have a colour", Ink{Width: 120, Height: 60, Painted: 7200, Tinted: MinTinted, Colours: 2}, ""},
		{"a canvas with nothing on it", Ink{Width: 120, Height: 60}, "the map has nothing drawn on it (its canvas is 120 by 60 pixels)"},
		{"a canvas that has no size", Ink{}, "the map has nothing drawn on it (its canvas is 0 by 0 pixels)"},
		{"a picture drawn in black and grey", Ink{Width: 120, Height: 60, Painted: 7200, Colours: 2}, "the map is drawn in black and grey: none of its 7200 painted pixels has a colour"},
		{"a picture that is black and grey but for a few pixels", Ink{Width: 120, Height: 60, Painted: 7200, Tinted: MinTinted - 1, Colours: 3}, "the map is drawn in black and grey but for 15 of its 7200 painted pixels"},
	} {
		err := c.ink.Colourful("the map")
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s fails: %v", c.name, err)
		case c.want != "" && err == nil:
			t.Errorf("%s passes", c.name)
		case c.want != "" && !strings.Contains(err.Error(), c.want):
			t.Errorf("%s: the failure is\n%v\nwant it to say %q", c.name, err, c.want)
		}
	}
	if !(Ink{Painted: 5}).Grey() || (Ink{}).Grey() || (Ink{Painted: 5, Tinted: 1}).Grey() {
		t.Error("Grey does not tell a canvas that is painted without a colour from a blank one and from one that has a colour")
	}
}

// inkPage is a page of canvases, each drawn as a picture of the interface may be: in black, in black and the greys that it mixes with white
// (what the map is where the colours of its page were read as black), in the colours of its theme, in the dark colours of its dark theme
// with a few light shapes on them, not at all, and a moment after the page has loaded.
const inkPage = `<!doctype html><title>ink</title><link rel="icon" href="data:,">
<canvas id="empty" width="120" height="60"></canvas>
<canvas id="zero" width="0" height="0"></canvas>
<canvas id="black" width="120" height="60"></canvas>
<canvas id="grey" width="120" height="60"></canvas>
<canvas id="faint" width="120" height="60"></canvas>
<canvas id="coloured" width="120" height="60"></canvas>
<canvas id="dark" width="120" height="60"></canvas>
<canvas id="bitmap" width="120" height="60"></canvas>
<canvas id="late" width="120" height="60"></canvas>
<canvas id="entering" width="120" height="60"></canvas>
<script>
	const draw = (id, paint) => paint(document.getElementById(id).getContext("2d"));
	const fill = (c, colour, x, y, w, h) => { c.fillStyle = colour; c.fillRect(x, y, w, h); };
	// What a picture is that read the colours of its page as black: everything it draws is black, its soft edges too.
	draw("black", (c) => { fill(c, "#000", 0, 0, 120, 60); c.fillStyle = "#000"; c.beginPath(); c.arc(60, 30, 20.5, 0, 7); c.fill(); });
	// The bodies of the nodes of the map, which are the colour of their container mixed with white (atlas-draw.ts), and its sheen of white.
	draw("grey", (c) => { fill(c, "#000", 0, 0, 120, 60); fill(c, "#666", 10, 10, 40, 20); fill(c, "rgba(255, 255, 255, 0.5)", 60, 10, 40, 20); });
	draw("faint", (c) => { fill(c, "#000", 0, 0, 120, 60); fill(c, "#88521c", 0, 0, 3, 3); });
	draw("coloured", (c) => { fill(c, "#fff8f5", 0, 0, 120, 60); fill(c, "#88521c", 10, 10, 40, 20); c.fillStyle = "#006a6a"; c.beginPath(); c.arc(90, 30, 15, 0, 7); c.fill(); });
	draw("dark", (c) => { fill(c, "#19120c", 0, 0, 120, 60); fill(c, "#ffb779", 10, 10, 40, 20); });
	document.getElementById("bitmap").getContext("bitmaprenderer");
	// A picture on its entrance: a few pixels of a colour at first, and then the shapes.
	draw("entering", (c) => { fill(c, "#fff8f5", 0, 0, 120, 60); fill(c, "#88521c", 0, 0, 3, 3); });
	setTimeout(() => draw("entering", (c) => { fill(c, "#fff8f5", 0, 0, 120, 60); fill(c, "#88521c", 10, 10, 40, 20); c.fillStyle = "#006a6a"; c.beginPath(); c.arc(90, 30, 15, 0, 7); c.fill(); }), 500);
	setTimeout(() => draw("late", (c) => { fill(c, "#fff8f5", 0, 0, 120, 60); fill(c, "#88521c", 10, 10, 40, 20); }), 400);
</script>`

func TestACanvasThatIsBlackIsToldFromOneThatIsInColoursInChrome(t *testing.T) {
	tab, base := serve(t, page(inkPage))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		selector string
		check    func(Ink) bool
		want     string // what the failure of Colourful says, "" for a canvas that passes
	}{
		{"#empty", func(i Ink) bool { return i.Painted == 0 && i.Width == 120 && i.Height == 60 }, "has nothing drawn on it"},
		{"#zero", func(i Ink) bool { return i.Painted == 0 && i.Width == 0 }, "has nothing drawn on it"},
		{"#black", func(i Ink) bool { return i.Painted == 7200 && i.Tinted == 0 && i.Colours == 1 && i.Grey() }, "is drawn in black and grey"},
		// Where every colour of the page is read as black the map still has greys on it: they are not colours.
		{"#grey", func(i Ink) bool { return i.Painted == 7200 && i.Tinted == 0 && i.Colours >= 3 && i.Grey() }, "is drawn in black and grey"},
		{"#faint", func(i Ink) bool { return i.Painted == 7200 && i.Tinted == 9 }, "drawn in black and grey but for 9 of its 7200 painted pixels"},
		{"#coloured", func(i Ink) bool { return i.Painted == 7200 && i.Tinted > 1300 && i.Colours >= 3 }, ""},
		{"#dark", func(i Ink) bool { return i.Painted == 7200 && i.Tinted == 800 && i.Colours == 2 }, ""},
	} {
		ink, err := CanvasInk(tab, c.selector)
		if err != nil {
			t.Errorf("%s: %v", c.selector, err)
			continue
		}
		if !c.check(ink) {
			t.Errorf("%s holds %v, which is not what was drawn on it", c.selector, ink)
		}
		switch failure := ink.Colourful(c.selector); {
		case c.want == "" && failure != nil:
			t.Errorf("%s is drawn in colours, and fails: %v", c.selector, failure)
		case c.want != "" && failure == nil:
			t.Errorf("%s passes (%v), and it is not drawn in colours", c.selector, ink)
		case c.want != "" && !strings.Contains(failure.Error(), c.want):
			t.Errorf("%s: the failure is\n%v\nwant it to say %q", c.selector, failure, c.want)
		}
	}

	// Where there is no canvas, or the canvas gives no pixels, the page is not read as a picture with nothing on it.
	if _, err := CanvasInk(tab, "#nothing"); err == nil || !strings.Contains(err.Error(), "the page has no canvas at #nothing") {
		t.Errorf("a canvas that is not on the page was read: %v", err)
	}
	if _, err := CanvasInk(tab, "#bitmap"); err == nil || !strings.Contains(err.Error(), "does not give its pixels") {
		t.Errorf("a canvas that is not drawn on in two dimensions was read: %v", err)
	}
}

func TestAPictureInColoursIsWaitedForAndNoLongerThanTheTimeThatWasGiven(t *testing.T) {
	tab, base := serve(t, page(inkPage))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	// A picture that is drawn a moment after the page has loaded is waited for, as the web interface draws its first frame after it says that it is ready.
	ink, err := WaitColourful(tab, "#late", "the late picture", 20*time.Second)
	if err != nil || ink.Painted != 7200 || ink.Colourful("the late picture") != nil {
		t.Errorf("a picture that was drawn after the page loaded was waited for: %v, %v", ink, err)
	}
	// So is one that comes in over its entrance, whose first frame has a few shapes on it (those of the sparse canvas, which has nine pixels
	// that have a colour at first) and not what a picture in colours has.
	ink, err = WaitColourful(tab, "#entering", "the entering picture", 20*time.Second)
	if err != nil || ink.Tinted < 1300 {
		t.Errorf("a picture that comes in over its entrance was not waited for until it was in colours: %v, %v", ink, err)
	}
	// One that never is in them is waited for as long as it was said, and no longer, and the failure says what it held.
	for _, c := range []struct{ selector, want string }{
		{"#empty", "the picture has nothing drawn on it (its canvas is 120 by 60 pixels), 0.3 s after it was first read"},
		{"#black", "the picture is drawn in black and grey: none of its 7200 painted pixels has a colour (the colours of its page were read as black), 0.3 s after it was first read"},
		{"#grey", "the picture is drawn in black and grey"},
	} {
		began := time.Now()
		if _, err := WaitColourful(tab, c.selector, "the picture", 300*time.Millisecond); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s was waited for: %v, want it to say %q", c.selector, err, c.want)
		}
		if took := time.Since(began); took < 300*time.Millisecond || took > 10*time.Second {
			t.Errorf("the wait for %s took %v, where it was given 0.3 s", c.selector, took)
		}
	}
	// One that the page does not have is no wait.
	began := time.Now()
	if _, err := WaitColourful(tab, "#nothing", "the picture", 20*time.Second); err == nil || !strings.Contains(err.Error(), "the page has no canvas at #nothing") {
		t.Errorf("a canvas that is not on the page was waited for: %v", err)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("a canvas that is not on the page was waited for, for %v", took)
	}
}

// ---- the colours that the browser knows

// webSource is a file of the sources of the web interface, or ends the test where there is no repository to read them from.
func webSource(t *testing.T, name string) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; dir = filepath.Dir(dir) {
		if source, err := os.ReadFile(filepath.Join(dir, "mygo", "web", "src", name)); err == nil {
			return string(source)
		}
		if filepath.Dir(dir) == dir {
			t.Skip("no repository to read the interface from")
		}
	}
}

// knownColoursPage is a page with the style sheet of the interface, and the script that makes its roles colours that the browser knows
// as theme-fade.ts does (mygo/web/src/theme-fade.ts: `rolesOf` and `movable`, which register every `--m3-…` property of the style
// sheets whose value is a colour, as a `<color>`), and reads them in the themes, and half way between.
func knownColoursPage(sheet string) string {
	return `<!doctype html><title>known colours</title><link rel="icon" href="data:,">
<style>` + sheet + `</style>
<script>
	const root = document.documentElement;
	const names = () => {
		const found = new Set();
		const read = (rules) => {
			for (const rule of Array.from(rules ?? [])) {
				const style = rule.style;
				if (style) for (let i = 0; i < style.length; i++) if (style[i].startsWith("--m3-")) found.add(style[i]);
				read(rule.cssRules);
			}
		};
		for (const sheet of Array.from(document.styleSheets)) { try { read(sheet.cssRules); } catch {} }
		return [...found];
	};
	let known = [];
	// Every value is read before the first colour is made known, as theme-fade.ts does.
	window.makeKnown = () => {
		const computed = getComputedStyle(root);
		const colours = names().filter((name) => { const value = computed.getPropertyValue(name).trim(); return value !== "" && CSS.supports("color", value); });
		for (const name of colours) CSS.registerProperty({ name, syntax: "<color>", inherits: true, initialValue: "transparent" });
		known = colours;
		return colours;
	};
	window.read = (theme) => {
		root.dataset.theme = theme;
		const computed = getComputedStyle(root);
		return JSON.stringify(Object.fromEntries(names().map((name) => [name, computed.getPropertyValue(name).trim()])));
	};
	// A fade that is long enough to be read in its middle on a computer that is busy.
	window.halfway = async (to, milliseconds, after) => {
		root.style.transition = known.map((name) => name + " " + milliseconds + "ms linear").join(",");
		root.dataset.theme = to;
		await new Promise((done) => setTimeout(done, after));
		const value = getComputedStyle(root).getPropertyValue("--m3-surface").trim();
		root.style.transition = "";
		return value;
	};
</script>`
}

// colours are the roles that a block of the style sheet sets for a theme, in the notation that it writes them in: `--m3-surface: #fff8f5;`.
func colours(t *testing.T, sheet, theme string) map[string][3]int {
	t.Helper()
	block := regexp.MustCompile(`:root\[data-theme=` + theme + `\]\s*\{([^}]*)\}`).FindStringSubmatch(sheet)
	if block == nil {
		t.Fatalf("the style sheet has no block for the %s theme", theme)
	}
	found := map[string][3]int{}
	for _, m := range regexp.MustCompile(`(--m3-[a-z0-9-]+):\s*#([0-9a-fA-F]{6});`).FindAllStringSubmatch(block[1], -1) {
		n, err := strconv.ParseUint(m[2], 16, 32)
		if err != nil {
			t.Fatal(err)
		}
		found[m[1]] = [3]int{int(n >> 16), int(n >> 8 & 255), int(n & 255)}
	}
	if len(found) < 20 {
		t.Fatalf("the %s theme of the style sheet has %d roles that are colours", theme, len(found))
	}
	return found
}

// rgbOf reads the notation `rgb(103, 80, 164)` that Chrome gives back of a colour that it knows (fractions too, which a colour on its way
// between two may have): the notation that parseColor of mygo/web/src/color.ts reads, with the others of CSS, and whose strings are in
// mygo/web/src/color.test.ts.
var rgbOf = regexp.MustCompile(`^rgb\((\d+(?:\.\d+)?), (\d+(?:\.\d+)?), (\d+(?:\.\d+)?)\)$`)

func channels(t *testing.T, name, text string) [3]float64 {
	t.Helper()
	m := rgbOf.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("%s reads %q once the browser knows it for a colour, which is not the rgb(r, g, b) that the interface reads (color.ts): "+
			"if the browser says colours in another notation now, parseColor and its tests have to read it before this one does", name, text)
	}
	var out [3]float64
	for i := range out {
		out[i], _ = strconv.ParseFloat(m[i+1], 64)
	}
	return out
}

// The roles of the colour scheme, which the pictures read from the style of the page (`readPalette` of color.ts), are given back by the
// browser as `rgb(…)` once theme-fade.ts has made them colours that it knows, as the first change of the theme does, and no longer as the
// `#rrggbb` of the style sheet. A reader that took only the hex read black, in every picture and every part that draws on a canvas, for
// as long as the page stayed open. They have to be, in every theme and half way between, the colours of the style sheet.
func TestTheRolesThatTheFadeMakesKnownAreGivenBackAsRGBAndAreTheColoursOfTheStyleSheet(t *testing.T) {
	sheet := webSource(t, "theme.css")
	tab, base := serve(t, page(knownColoursPage(sheet)))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	themes := map[string]map[string][3]int{"light": colours(t, sheet, "light"), "dark": colours(t, sheet, "dark")}
	read := func(theme string) map[string]string {
		t.Helper()
		text, err := chromedp.Run(tab, chromedp.Evaluate[string](fmt.Sprintf("read(%q)", theme)))
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]string
		if err := json.Unmarshal([]byte(text), &values); err != nil {
			t.Fatal(err)
		}
		return values
	}

	// As the style sheet writes them, before: the page that reads them takes the hex.
	for theme, roles := range themes {
		values := read(theme)
		for name, want := range roles {
			if got := values[name]; !strings.EqualFold(got, fmt.Sprintf("#%02x%02x%02x", want[0], want[1], want[2])) {
				t.Errorf("before the roles are made colours, %s of the %s theme reads %q, and the style sheet writes %v", name, theme, got, want)
			}
		}
	}

	made, err := chromedp.Run(tab, chromedp.Evaluate[[]string]("makeKnown()"))
	if err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		for name := range themes[theme] {
			found := false
			for _, one := range made {
				found = found || one == name
			}
			if !found {
				t.Errorf("%s of the %s theme is a colour, and the fade does not make it known: %v", name, theme, made)
			}
		}
	}

	// After: every role is the colour that the style sheet writes, in a notation that is not its own, and not black unless it is.
	for theme, roles := range themes {
		values := read(theme)
		for name, want := range roles {
			got := channels(t, name+" of the "+theme+" theme", values[name])
			if got != [3]float64{float64(want[0]), float64(want[1]), float64(want[2])} {
				t.Errorf("after the roles are made colours, %s of the %s theme reads %q, and the style sheet writes %v", name, theme, values[name], want)
			}
		}
		if primary := channels(t, "--m3-primary", values["--m3-primary"]); primary == [3]float64{} {
			t.Errorf("the primary colour of the %s theme is black once the roles are made colours: %q", theme, values["--m3-primary"])
		}
	}

	// Half way between two themes the colour is a colour of the same notation, between the one that it goes from and the one that it goes
	// to, and the pictures that read it then (a frame after the theme changes) do not read black either.
	light, dark := themes["light"]["--m3-surface"], themes["dark"]["--m3-surface"]
	if _, err := chromedp.Run(tab, chromedp.Evaluate[string](`read("light")`)); err != nil {
		t.Fatal(err)
	}
	text, err := chromedp.Run(tab, chromedp.Evaluate[string](`halfway("dark", 3000, 300)`, chromedp.EvalAwaitPromise))
	if err != nil {
		t.Fatal(err)
	}
	got := channels(t, "--m3-surface", text)
	for i := range got {
		low, high := float64(min(light[i], dark[i])), float64(max(light[i], dark[i]))
		if got[i] < low || got[i] > high {
			t.Errorf("--m3-surface reads %q half way from the light theme to the dark one, which is not between them (%v and %v)", text, light, dark)
		}
	}
	if got == [3]float64{float64(light[0]), float64(light[1]), float64(light[2])} || got == [3]float64{float64(dark[0]), float64(dark[1]), float64(dark[2])} {
		t.Logf("--m3-surface read %q after 0.3 s of a fade of 3 s, which is no colour between the two (a computer that is busy?)", text)
	}
}
