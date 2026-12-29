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
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
)

// webSources is what the web interface is made from: its scripts, its style sheet and its page. The page that the gateway serves is
// built from them, last; the flows are held to what they say, so that a change of the sources that the flows do not follow is found
// before the page is built.
func webSources(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "mygo", "web")
	files, err := filepath.Glob(filepath.Join(root, "src", "*"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, filepath.Join(root, "index.html"))
	var all strings.Builder
	for _, file := range files {
		if strings.HasSuffix(file, ".test.ts") {
			continue
		}
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(content)
		all.WriteByte('\n')
	}
	return all.String()
}

// The flows of the motion find the parts that move by the identifiers and classes that the sources of the page give them, and name
// the animations that the style sheet runs on them.
func TestTheMotionFlowsLookForWhatTheSourcesOfThePageHave(t *testing.T) {
	sources := webSources(t)
	for _, word := range []string{
		// What the scripts make: the step of a sheet, the buttons that change it, the section of the groups, the lists of the sheet of a
		// group, and the wrapper of a row that folds.
		"sheetstep", `id="sheetBody"`, `id="planBtn"`, `id="planBack"`, `id="planText"`, `id="planBody"`, `id="groupsCard"`, `id="groupList"`,
		`id="groupMembers"`, `class="rowopen"`, `class="t-body muted"`, `"nrow"`, `class="nclip"`,
		// What the style sheet moves them with.
		".sheetstep.forward", ".sheetstep.back", "@keyframes vtFromEnd", "@keyframes vtFromStart", "@keyframes rowIn{", "@keyframes rowInList{",
		".nrow.leaving{grid-template-rows:0fr", ".nlist>.nrow.arriving",
	} {
		if !strings.Contains(sources, word) {
			t.Errorf("the flows of the motion look for %q, which the sources of the web interface do not have", word)
		}
	}
	// The selectors that the flows watch are made of those words.
	for _, selector := range []string{sheetStep, groupsFold, memberFold, noMemberFold, groupFold("motion")} {
		if strings.Count(selector, "(") != strings.Count(selector, ")") || strings.Count(selector, "[") != strings.Count(selector, "]") {
			t.Errorf("the selector %q is not balanced", selector)
		}
	}
}

// framesOf makes the recording of the frames that saw the left of one element, with the number of animations that the page ran in
// each frame after the first.
func framesOf(selector string, active int, lefts ...float64) chrome.Recording { //nolint:unparam // The selector is that of the case.
	var recording chrome.Recording
	for i, left := range lefts {
		recording = append(recording, chrome.Frame{At: float64(i) * 16, Boxes: map[string]chrome.Box{selector: {Element: 1, Left: left, Opacity: 1}}, Active: active * min(i, 1)})
	}
	return recording
}

// A spring is seen where the frames saw the part between its places, the way that it was to go; one that took its place at once is
// seen where the browser asks for less motion, and not where it does not.
func TestASpringIsSeenWhereTheFramesSawThePartOnItsWay(t *testing.T) {
	const selector = "#sheetBody .sheetstep"
	slid := framesOf(selector, 0, 168, 168, 168, 155.2, 141.3, 133, 129.2, 128.3, 128, 128, 128, 128)
	if said, err := slides("the step", selector, -1).seen(slid); err != nil || !strings.Contains(said, "168.0 to 128.0, seen on its way in 4 of 12 frames") {
		t.Errorf("a step that came in from the end in 12 frames: %q, %v", said, err)
	}
	if _, err := slides("the step", selector, 1).seen(slid); err == nil || !strings.Contains(err.Error(), "from 168.0 to 128.0, the other way") {
		t.Errorf("a step that came from the end was seen as one that came from the start: %v", err)
	}
	if _, err := slides("the step", selector, -1).still(slid); err == nil || !strings.Contains(err.Error(), "where the browser asks for less motion") {
		t.Errorf("a step that came in on a spring was seen as one that took its place at once: %v", err)
	}

	jumped := framesOf(selector, 0, 168, 168, 128, 128, 128, 128, 128, 128)
	if _, err := slides("the step", selector, -1).seen(jumped); err == nil || !strings.Contains(err.Error(), "between its places in 0 of 8 frames") {
		t.Errorf("a step that took its place at once was seen on a spring: %v", err)
	}
	if said, err := slides("the step", selector, -1).still(jumped); err != nil || !strings.Contains(said, "seen on its way in 0 of 8 frames") {
		t.Errorf("a step that took its place at once, where the browser asks for less motion: %q, %v", said, err)
	}
	if _, err := slides("the step", selector, -1).still(nil); err == nil {
		t.Error("a step that was in no frame took its place at once")
	}
	// A part that is in its place in its first frame came as the page makes it come for a person who asks for less motion; one that was
	// seen where it comes from first, if for a frame, did not.
	if said, err := slides("the step", selector, -1).inPlace(jumped); err == nil {
		t.Errorf("a step that was seen where it came from for a frame was in its place at once: %q", said)
	} else if !strings.Contains(err.Error(), "it was 168.0 in its first frame, and 128.0 where it came to rest") {
		t.Errorf("a step that was seen where it came from for a frame: %v", err)
	}
	there := framesOf(selector, 0, 128, 128, 128, 128, 128, 128, 128, 128)
	if said, err := slides("the step", selector, -1).inPlace(there); err != nil || !strings.Contains(said, "128.0 to 128.0, seen on its way in 0 of 8 frames") {
		t.Errorf("a step that was in its place in its first frame: %q, %v", said, err)
	}
	if _, err := slides("the step", selector, -1).seen(there); err == nil || !strings.Contains(err.Error(), "it began 0.0 from its end") {
		t.Errorf("a step that was in its place all the time was seen on a spring: %v", err)
	}

	// Where the page still runs animations when the recording ends, the springs have not come to rest.
	running := framesOf(selector, 2, 168, 168, 168, 155.2, 141.3, 133, 129.2, 128.3, 128, 128, 128, 128)
	if err := expect(running, slides("the step", selector, -1)); err == nil || !strings.Contains(err.Error(), "still runs 2 animations in its last frame") {
		t.Errorf("a page that went on running animations was at rest: %v", err)
	}
	if err := expect(slid, slides("the step", selector, -1), fades("the opacity", selector, 1)); err == nil || !strings.Contains(err.Error(), "the opacity") {
		t.Errorf("an opacity that stayed what it was was seen on a spring: %v", err)
	}
}

// The animations that the style sheet ran on a part are those that it names.
func TestAPartRanOnTheSpringsThatTheStyleSheetNamesIt(t *testing.T) {
	const selector = "#sheetBody .sheetstep"
	recording := chrome.Recording{{Boxes: map[string]chrome.Box{selector: {Element: 3, Running: []string{"vtFromEnd", "fadeIn"}}}}}
	if err := ranOn("the step", recording, selector, "fadeIn", "vtFromEnd"); err != nil {
		t.Errorf("a step that ran vtFromEnd and fadeIn: %v", err)
	}
	if err := ranOn("the step", recording, selector, "vtFromStart"); err == nil || !strings.Contains(err.Error(), "fadeIn, vtFromEnd, which lack vtFromStart") {
		t.Errorf("a step that came from the end ran vtFromStart: %v", err)
	}
}

// stepPage is a sheet that has a step, and two buttons that change it: one makes the step that comes forward, with the class that the
// style sheet gives the motion to, and the other makes it as a page that has no motion does. The style sheet is that of the web
// interface.
func stepPage(t *testing.T) http.Handler {
	t.Helper()
	css, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "mygo", "web", "src", "theme.css"))
	if err != nil {
		t.Fatal(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<!doctype html><title>sheet</title><link rel="icon" href="data:,"><style>%s</style>
<div id="sheet" class="open"><div id="sheetBody"><div class="sheetstep"><button type="button" data-way="forward">Preview</button>
<button type="button" data-way="">Jump</button></div></div></div>
<script>
document.getElementById("sheetBody").addEventListener("click", (event) => {
  const way = event.target.dataset.way;
  if (way === undefined) return;
  const next = document.createElement("div");
  next.className = ("sheetstep " + way).trim();
  next.id = "planBody";
  next.innerHTML = "<p>the plan</p>";
  document.getElementById("sheetBody").replaceChildren(next);
});
</script>`, css)
	})
}

// A step that the sheet comes to is recorded frame by frame in Chrome: it is seen on a spring with the class that the style sheet
// moves, it is seen taking its place at once where the page has not the class (a step that comes with no motion fails the check, as
// it must), and where the browser asks for less motion the step with the class is in its place at once.
func TestAStepOfTheSheetIsRecordedFrameByFrameInChrome(t *testing.T) {
	tab, base := browserFor(t, stepPage(t))
	p := &pages{tab: tab, base: base, wait: 10 * time.Second}
	const (
		sel     = "#sheetBody .sheetstep"
		arrived = `!!document.getElementById("planBody")`
	)
	open := func() {
		t.Helper()
		if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
			t.Fatal(err)
		}
	}
	forward := func() chrome.Recording {
		t.Helper()
		recording, err := p.watching("the preview", arrived, []string{sel}, p.tap("preview", "#sheet", "Preview"))
		if err != nil {
			t.Fatal(err)
		}
		return recording
	}

	open()
	recording := forward()
	if err := expect(recording, slides("the step comes in from the end", sel, -1), fades("the step fades in", sel, 1)); err != nil {
		t.Errorf("the step that comes forward: %v", err)
	}
	if err := ranOn("the step", recording, sel, "vtFromEnd", "fadeIn"); err != nil {
		t.Error(err)
	}
	t.Logf("the step that comes forward, its left: %.1f", recording.Of(sel, chrome.Left).Trace(0.5))

	// A step that has no class comes as the page before the motion did: at once, and the check says so.
	open()
	recording, err := p.watching("the jump", arrived, []string{sel}, p.tap("jump", "#sheet", "Jump"))
	if err != nil {
		t.Fatal(err)
	}
	if err := expect(recording, slides("the step comes in from the end", sel, -1)); err == nil || !strings.Contains(err.Error(), "it began 0.0 from its end") {
		t.Errorf("a step that came with no motion was seen on a spring: %v", err)
	}
	if _, err := slides("the step", sel, -1).still(recording); err != nil {
		t.Errorf("a step that came with no motion, where the browser asks for less: %v", err)
	}

	// Where the browser asks for less motion, the step that has the class takes its place at once.
	open()
	if err := chrome.Emulate(tab, "light", true); err != nil {
		t.Fatal(err)
	}
	recording = forward()
	if err := expectStill(recording, slides("the step comes in from the end", sel, -1), fades("the step fades in", sel, 1)); err != nil {
		t.Errorf("the step that comes forward where the browser asks for less motion: %v", err)
	}
	if err := expect(recording, slides("the step comes in from the end", sel, -1)); err == nil {
		t.Error("a step that took its place at once, where the browser asks for less motion, was seen on a spring")
	}
}

// A recording that is stopped when the step fails does not stay in the page: the next one starts afresh.
func TestAStepThatFailsEndsItsRecording(t *testing.T) {
	tab, base := browserFor(t, stepPage(t))
	p := &pages{tab: tab, base: base, wait: 500 * time.Millisecond}
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	if _, err := p.watching("the preview", `!!document.getElementById("planBody")`, []string{"#sheetBody .sheetstep"}, p.tap("press what is not there", "#sheet", "Nowhere")); err == nil ||
		!strings.Contains(err.Error(), `the button "Nowhere"`) {
		t.Fatalf("a step that finds no button: %v", err)
	}
	running, err := evaluate[bool](p, `window.__vfoxRecorder?.running === true`)
	if err != nil {
		t.Fatal(err)
	}
	if running {
		t.Error("the page is still recorded after the step failed")
	}
	// The wait that fails, where the step has done what it does and the page shows nothing of it, ends it too.
	if _, err := p.watching("what never comes", `!!document.getElementById("never")`, []string{"#sheetBody .sheetstep"}, p.tap("preview", "#sheet", "Preview")); err == nil ||
		!strings.Contains(err.Error(), "timed out waiting for what never comes") {
		t.Fatalf("a page that shows nothing of what the step leads to: %v", err)
	}
	if running, err = evaluate[bool](p, `window.__vfoxRecorder?.running === true`); err != nil || running {
		t.Errorf("the page is still recorded after what it was waited for never came (%v)", err)
	}
}
