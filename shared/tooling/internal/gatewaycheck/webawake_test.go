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
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
)

// The flow of the awake pictures finds the pictures by the identifiers that the page gives them.
func TestTheAwakeFlowLooksForWhatTheSourcesOfThePageHave(t *testing.T) {
	sources := webSources(t)
	for _, word := range []string{
		`<vfox-atlas id="` + strings.TrimPrefix(mapPicture, "#") + `"`,
		`<vfox-activity id="` + strings.TrimPrefix(installsPicture, "#") + `"`,
	} {
		if !strings.Contains(sources, word) {
			t.Errorf("the flow of the awake pictures looks for %q, which the sources of the web interface do not have", word)
		}
	}
}

// The flow is one of those of the web check, run after the pair and the first installation, which leave the pictures that it holds to the policy.
func TestTheAwakeFlowIsOneOfTheFlowsOfTheWebCheck(t *testing.T) {
	source, err := os.ReadFile("web.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	flow := strings.Index(text, `"flow-awake"`)
	install := strings.Index(text, `"flow-install"`)
	census := strings.Index(text, `w.doing("take the census of the pages")`)
	if flow < 0 || install < 0 || census < 0 || flow < install || flow > census {
		t.Errorf("the flow of the awake pictures is at %d in web.go, which is not between the installation (%d) and the census (%d)", flow, install, census)
	}
	if !strings.Contains(text, "return w.awake(tab)") {
		t.Error("the flow named flow-awake does not run w.awake")
	}
}

// A flow that failed keeps a picture of the tab that counted the frames, which shows the page that it failed on, and one that passed keeps
// none: the picture that the web check takes of a flow that failed is of the tab that the other flows go on in.
func TestAFlowThatFailedKeepsAPictureOfTheTabThatCounted(t *testing.T) {
	tab, base := browserFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><title>counting</title><link rel="icon" href="data:,"><body style="margin:0;background:#cc0000">`))
	}))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	file := func(w *webCheck) string { return filepath.Join(w.output, "pictures", awakeTabPicture+".png") }

	passed := &webCheck{output: t.TempDir()}
	passed.keepTheTab(tab, nil)
	if _, err := os.Stat(file(passed)); err == nil {
		t.Error("a flow that passed keeps a picture of its tab")
	}

	failed := &webCheck{output: t.TempDir()}
	failed.keepTheTab(tab, errors.New("the page asked for a frame 11.6 s after it was shown"))
	image, err := os.ReadFile(file(failed))
	if err != nil {
		t.Fatalf("a flow that failed keeps no picture of its tab: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(image))
	if err != nil {
		t.Fatalf("the picture of the tab is not a PNG: %v", err)
	}
	// It is the page of the tab, which is red, and not what a tab has that shows none.
	if r, g, b, _ := decoded.At(5, 5).RGBA(); r>>8 < 0xb0 || g>>8 > 0x40 || b>>8 > 0x40 {
		t.Errorf("the picture of the tab shows (%d, %d, %d) where the page is red", r>>8, g>>8, b>>8)
	}

	// Without a directory for the pictures nothing is written, and nothing fails.
	(&webCheck{}).keepTheTab(tab, errors.New("failed"))
}

// The flow keeps the picture of its tab with the error that it ends with, whichever line of it ends it, and before the tab is closed.
func TestTheAwakeFlowKeepsThePictureOfItsTabWhereverItFails(t *testing.T) {
	source, err := os.ReadFile("webawake.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	start := strings.Index(text, "func (w *webCheck) awake(tab context.Context) (err error) {")
	if start < 0 {
		t.Fatal("w.awake is not a function that returns the error that it ends with, by name")
	}
	body := text[start:]
	body = body[:strings.Index(body, "\n}\n")]
	if !keepsThePictureBeforeTheTabCloses(body) {
		t.Error("the flow does not keep the picture of its tab, with the error that it ends with, in a deferred call that is written after the " +
			"one that closes the tab, so that it runs on a tab that is still open")
	}
}

// Deferred calls run last to first: the one that closes the tab is written first, so that it runs after the one that keeps the picture.
func keepsThePictureBeforeTheTabCloses(body string) bool {
	keep := strings.Index(body, "defer func() { w.keepTheTab(other, err) }()")
	closing := strings.Index(body, "defer closeOther()")
	return keep >= 0 && closing >= 0 && keep > closing
}

func TestTheOrderOfTheCallsThatKeepAndCloseTheTabIsReadFromTheSource(t *testing.T) {
	for _, c := range []struct {
		name string
		body string
		want bool
	}{
		{"closed first and kept after, which runs the other way round", "defer closeOther()\ndefer func() { w.keepTheTab(other, err) }()", true},
		{"kept first, which runs when the tab is closed already", "defer func() { w.keepTheTab(other, err) }()\ndefer closeOther()", false},
		{"never kept", "defer closeOther()", false},
		{"kept, with another error than the one that the flow ends with", "defer closeOther()\ndefer func() { w.keepTheTab(other, nil) }()", false},
		{"never closed", "defer func() { w.keepTheTab(other, err) }()", false},
	} {
		if got := keepsThePictureBeforeTheTabCloses(c.body); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The map is held to the tail of the other pictures, crowded or not: it is awake as the page is shown, while the pointer is over it anywhere,
// and for a tail after the pointer has gone. The page is one such map, which keeps the tail that its query says ("tail", in milliseconds)
// and draws its first frame a moment after the page is ready where the query says so ("late").
const mapPage = `<!doctype html><title>map</title><link rel="icon" href="data:,">
<style>body { margin: 0; } #atlas { position: absolute; left: 100px; top: 100px; width: 300px; height: 200px; cursor: grab; }</style>
<div id="atlas"></div>
<script>
(() => {
	const query = new URLSearchParams(location.search);
	const tail = Number(query.get("tail") ?? 0);
	const map = document.getElementById("atlas");
	// The first frame of the map, which comes a moment after the page is ready where the page is busy ("late", in milliseconds): its canvas
	// has the size that it was drawn at.
	setTimeout(() => {
		const canvas = document.createElement("canvas");
		canvas.width = 300;
		canvas.height = 200;
		canvas.style.display = "block";
		map.prepend(canvas);
	}, Number(query.get("late") ?? 0));
	let until = performance.now() + 300;
	let held = false;
	let running = false;
	const tick = () => {
		running = false;
		if (document.hidden) return;
		if (held || performance.now() < until) {
			running = true;
			setTimeout(() => requestAnimationFrame(tick), 33);
		}
	};
	const wake = () => {
		if (!running) {
			running = true;
			requestAnimationFrame(tick);
		}
	};
	const letGo = () => {
		held = false;
		until = performance.now() + tail;
		wake();
	};
	map.addEventListener("pointermove", () => {
		if (!held) {
			held = true;
			wake();
		}
	});
	map.addEventListener("pointerleave", () => { if (held) letGo(); });
	addEventListener("visibilitychange", () => { if (!document.hidden) wake(); });
	running = true;
	requestAnimationFrame(tick);
})();
</script>`

// quickly are the numbers of the policy in a fifth of the time, for pages that keep a tail of 600 ms.
func quickly() chrome.Awake {
	return chrome.Awake{
		Entrance: 300 * time.Millisecond, Tail: 600 * time.Millisecond, Slack: 600 * time.Millisecond, Quiet: 500 * time.Millisecond,
		Rest: 1200 * time.Millisecond, Beat: 400 * time.Millisecond, Rate: 30, Poll: 50 * time.Millisecond,
	}
}

func TestTheMapIsHeldToTheTailOfTheOtherPictures(t *testing.T) {
	tab, base := browserFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(mapPage))
	}))
	if err := chrome.CountFrames(tab); err != nil {
		t.Fatal(err)
	}
	w := &webCheck{}
	open := func(query string) time.Time {
		t.Helper()
		if err := chrome.Away(tab); err != nil {
			t.Fatal(err)
		}
		if err := chromedp.Do(tab, chromedp.Navigate(base+"/?"+query)); err != nil {
			t.Fatal(err)
		}
		return time.Now()
	}
	for _, c := range []struct {
		name  string
		query string
		want  string // what the failure says, "" for a map that passes
	}{
		{"a map with the tail of the pictures", "tail=600", ""},
		{"a map with a tail that is too long", "tail=2500", "it never rests"},
		{"a map with no tail, which cuts its motion off where the pointer goes", "tail=0", "which is no tail"},
		{"a map that draws its first frame after the page is ready", "tail=600&late=700", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			shown := open(c.query)
			touch, err := w.theMap(tab, quickly(), shown)
			switch {
			case c.want == "" && err != nil:
				t.Errorf("a map that keeps the policy fails: %v", err)
			case c.want != "" && err == nil:
				t.Errorf("the map passes the policy: it is %s", c.name)
			case c.want != "" && !strings.Contains(err.Error(), c.want):
				t.Errorf("the failure is\n%v\nwant it to say %q", err, c.want)
			}
			if touch == nil {
				t.Error("a map that was held to the policy gave no touch for the checks that follow")
			}
			// The page that comes to rest is touched by what the check gives, and wakes: the touch is the one that was held to the policy.
			if err == nil {
				if err := quickly().Rises(tab, "the touch of the map", touch); err != nil {
					t.Errorf("what the check gave to touch the map does not wake it: %v", err)
				}
			}
		})
	}
}

// A picture is drawn once its canvas has the size that it was drawn at, and a page that has none is as drawn as it will be, unless it is to
// come.
func TestAPictureIsDrawnOnceItsCanvasHasASize(t *testing.T) {
	tab, base := browserFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><title>blank</title><link rel="icon" href="data:,"><body>`))
	}))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name         string
		body         string
		loose, exact bool // the answers of drawn for a picture that may be missing, and for one that is to be there
	}{
		{"no picture", ``, true, false},
		{"a picture that has no canvas yet", `<div id="atlas"></div>`, false, false},
		{"a picture whose canvas has no size", `<div id="atlas"><canvas width="0" height="0"></canvas></div>`, false, false},
		{"a picture whose canvas has a size", `<div id="atlas"><canvas width="300" height="200"></canvas></div>`, true, true},
	} {
		if _, err := chromedp.Run(tab, chromedp.Evaluate[bool](fmt.Sprintf(`document.body.innerHTML = %q; true`, c.body))); err != nil {
			t.Fatal(err)
		}
		for must, want := range map[bool]bool{false: c.loose, true: c.exact} {
			got, err := chromedp.Run(tab, chromedp.Evaluate[bool](drawn(mapPicture, must)))
			if err != nil || got != want {
				t.Errorf("%s, where it is to be there (%v): drawn is %v (%v), want %v", c.name, must, got, err, want)
			}
		}
	}
}

// The flow watches the pictures from the frame that they are drawn in: it waits for the map before it takes the time that the page was shown,
// and for the pictures again once the page is loaded anew with less motion, before one of them is touched.
func TestTheAwakeFlowWaitsForThePicturesToBeDrawn(t *testing.T) {
	source, err := os.ReadFile("webawake.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	start := strings.Index(text, "func (w *webCheck) awake(tab context.Context) (err error) {")
	if start < 0 {
		t.Fatal("w.awake is not a function that returns the error that it ends with, by name")
	}
	body := text[start:]
	body = body[:strings.Index(body, "\n}\n")]
	for _, c := range [][2]string{
		{`w.waitDrawn(other, mapName, mapPicture, false)`, `shown := time.Now()`},
		{`chromedp.Reload()`, `w.waitDrawn(other, mapName+", with less motion,", mapPicture, false)`},
		{`chromedp.Reload()`, `w.waitDrawn(other, "the picture of the installations, with less motion,", installsPicture, true)`},
		{`w.waitDrawn(other, "the picture of the installations, with less motion,", installsPicture, true)`, `awake.Still(other, "the picture of the installations"`},
		{`w.waitDrawn(other, mapName+", with less motion,", mapPicture, false)`, `awake.Still(other, mapName, mapPicture, nil)`},
	} {
		if !appearsBefore(body, c[0], c[1]) {
			t.Errorf("the flow does not have %s before %s", c[0], c[1])
		}
	}
}

// appearsBefore says whether both are in the text, the first before the second.
func appearsBefore(text, first, second string) bool {
	a, b := strings.Index(text, first), strings.Index(text, second)
	return a >= 0 && b >= 0 && a < b
}

func TestAppearsBeforeReadsTheOrderOfTheText(t *testing.T) {
	for _, c := range []struct {
		text string
		want bool
	}{
		{"a b", true},
		{"b a", false},
		{"a", false},
		{"b", false},
		{"", false},
	} {
		if got := appearsBefore(c.text, "a", "b"); got != c.want {
			t.Errorf("a before b in %q: %v, want %v", c.text, got, c.want)
		}
	}
}

// The map that is not on the page is not one that keeps the policy.
func TestAPageThatHasNoMapFailsTheMapCheck(t *testing.T) {
	tab, base := browserFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><title>none</title><link rel="icon" href="data:,">`))
	}))
	if err := chrome.CountFrames(tab); err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	w := &webCheck{}
	if _, err := w.theMap(tab, quickly(), time.Now()); err == nil || !strings.Contains(err.Error(), "the page has no the map of what is in use (#atlas)") {
		t.Errorf("a page with no map passes: %v", err)
	}
	if shown, err := w.hasInstallsPicture(tab); err != nil || shown {
		t.Errorf("a page with no picture of the installations has one: %v, %v", shown, err)
	}
}
