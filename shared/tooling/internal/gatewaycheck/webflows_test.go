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
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The words of the page are said with their holes filled, and a word that the catalogues of the flows lack is a mistake of the
// flow that says it.
func TestTheFlowsSayTheWordsOfThePageWithTheirHolesFilled(t *testing.T) {
	// The action and the name, with a space between, as the desktop names the buttons of its rows (and not with a colon).
	if got := named("en", say("en", "planPick"), "nodejs"); got != "Add to plan nodejs" {
		t.Errorf("the label of the button that adds nodejs to the plan is %q", got)
	}
	if got := named("en", say("en", "projectGroupRemoveMember"), "api"); got != "Remove from group api" {
		t.Errorf("the label of the button that takes api out of a group is %q", got)
	}
	if got := say("en", "planDoneMany", "n", "3"); got != "3 commands done." {
		t.Errorf("the page says %q of three commands that ended", got)
	}
	if got := say("en", "planConflictLinked", "sdk", "flutter", "version", "system", "path", "/opt/flutter"); got != "flutter@system is a link to /opt/flutter." {
		t.Errorf("the page says %q of a version that is a link", got)
	}
	if got := lead("en", "updateCurrent"); got != "Current version" {
		t.Errorf("the words of the row of the version begin with %q", got)
	}
	if got := say("zh", "planTitle"); got != "预演安装计划" {
		t.Errorf("the plan is called %q in Chinese", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("a word that no catalogue of the flows has was said")
		}
	}()
	say("zh", "backupApplied")
}

// GitHub cannot be reached until a release is published, which is how a computer that is offline finds it, and then it answers as
// the API of GitHub does, with the fields that the application reads; it counts the questions.
func TestTheGitHubOfTheFlowsIsOfflineUntilItHasARelease(t *testing.T) {
	github := newReleases()
	t.Cleanup(github.close)
	// A client that keeps its connection asks again, where it finds the connection cut, as the client of Go does: the
	// questions are counted for one that does not.
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	t.Cleanup(client.CloseIdleConnections)
	if !strings.HasPrefix(github.address(), "http://127.0.0.1:") || !strings.HasSuffix(github.address(), "/repos/version-fox/vfox-plus/releases/latest") {
		t.Errorf("the application is told to ask %q for the newest release, which is no address of this computer, or not the path of GitHub", github.address())
	}
	if _, err := http.Get(github.address()); err == nil { //nolint:noctx,gosec // A server of this test.
		t.Error("GitHub answered while no release was published, want a connection that is cut")
	}
	if got := github.questions(); got != 1 {
		t.Errorf("GitHub was asked %d times, want 1", got)
	}
	if err := github.publish(newerTag, newerPage, newerNotes); err != nil {
		t.Fatal(err)
	}
	answer, err := client.Get(github.address()) //nolint:noctx,gosec // A server of this test.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = answer.Body.Close() }()
	body, _ := io.ReadAll(answer.Body)
	for _, want := range []string{`"tag_name":"v9.9.9"`, `"html_url":"https://github.com/version-fox/vfox-plus/releases/tag/v9.9.9"`, `"body":"## What's new`} {
		if answer.StatusCode != http.StatusOK || !strings.Contains(string(body), want) {
			t.Errorf("GitHub answered %d %s, which has no %s", answer.StatusCode, body, want)
		}
	}
	github.offline()
	if _, err := http.Get(github.address()); err == nil { //nolint:noctx,gosec // A server of this test.
		t.Error("GitHub answered after it was made unreachable")
	}
	if got := github.questions(); got != 3 {
		t.Errorf("GitHub was asked %d times, want 3", got)
	}
}

// The notes of the flow are the lines that the sheet shows, one each, with the marks of a heading and of a bullet left out:
// the heading, the first bullet, and the three that would run if they were markup, and the line after the blank one.
func TestTheNotesOfTheFlowHoldMarkupInEveryShapeThatCouldRun(t *testing.T) {
	var marks []string
	for _, line := range strings.Split(newerNotes, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		marks = append(marks, strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#-*+")))
	}
	if strings.Join(marks, "\n") != strings.Join(newerLines, "\n") {
		t.Errorf("the notes say\n%s\nand the flow looks for the lines\n%s", strings.Join(marks, "\n"), strings.Join(newerLines, "\n"))
	}
	for _, shape := range []string{"<script>", "<img", "onerror=", "<svg", "onload=", "javascript:"} {
		if !strings.Contains(newerNotes, shape) {
			t.Errorf("the notes have no %q, which markup that ran would use", shape)
		}
	}
}

// pageStyles are the rules of the style sheet of the page (mygo/web/src/theme.css) that the fake pages of these tests need as the
// page writes them: the button and the row of a list, which hold a text, and the rules of a count that rolls, which has the words
// that it says twice, once in a text that is transparent and is read aloud and once in the counter that the eye follows. A rule
// that the style sheet lacks fails the test, so that a page of the tests does not go on with a copy of what the page once drew.
func pageStyles(t *testing.T) string {
	t.Helper()
	sheet := string(repository(t, "mygo", "web", "src", "theme.css"))
	var rules []string
	for _, selector := range []string{".btn", ".list .item", ".countspoken", ".countnum", ".countnum>span:not([aria-hidden])", ".countnum>[aria-hidden]"} {
		rule := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(selector) + `\{[^}]*\}`).FindString(sheet)
		if rule == "" {
			t.Fatalf("theme.css has no rule for %s, which the fake pages of the flows draw as the page does", selector)
		}
		rules = append(rules, rule)
	}
	return strings.Join(rules, "\n")
}

// countedMarkup is what countedText of the page (mygo/web/src/count-text.ts) draws for the words that say a count, once the counter of
// motion.ts has put the number in (the elements and the styles that it gives them): the words whole in a text that is transparent
// and that assistive technology reads, and then the words again with the number in a counter, which assistive technology does not
// see; the counter holds the number whole in a text that no eye sees, and its digits, a place each. The test of the markup of the
// tests holds what it writes to the sources of the page.
func countedMarkup(text, number string) string {
	spoken := `<span class="countspoken">` + text + `</span>`
	before, after, found := strings.Cut(text, number)
	if !found {
		return spoken + `<span aria-hidden="true">` + text + `</span>`
	}
	var places strings.Builder
	for _, char := range number {
		width := ""
		if char >= '0' && char <= '9' {
			width = ";width:1ch"
		}
		places.WriteString(`<span style="position:relative;display:inline-block;text-align:center` + width + `"><span style="display:block">` + string(char) + `</span></span>`)
	}
	counter := `<span class="countnum"><span style="position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap">` + number + `</span>` +
		`<span aria-hidden="true" style="display:inline-flex;font-variant-numeric:tabular-nums">` + places.String() + `</span></span>`
	return spoken + `<span aria-hidden="true">` + before + counter + after + `</span>`
}

// The steps find a control as a person does, by its words or by the label that names it, among those that are shown and not
// disabled, in the part of the page that they are told; and a step that fails says what the page showed. The page has what the
// page of the web interface has where the flows read it: the button that opens the plan, whose label is a count that rolls and so
// is drawn twice; the row of a group, whose line says a count that rolls; and the line that the preview of an import says of a group.
func TestTheStepsFindTheControlThatHasTheLabel(t *testing.T) {
	const importLine = "Groups services: nodejs@22.21.0, /work/payments-api → nodejs@22.21.0, /work/payments-api, /work/legacy-services"
	page := strings.NewReplacer(
		"{styles}", pageStyles(t),
		"{plan}", countedMarkup("Plan (2)", "2"),
		"{row}", countedMarkup("2 projects", "2"),
		"{import}", importLine,
	).Replace(`<!doctype html><title>flows</title><link rel="icon" href="data:,">
<style>{styles}</style>
<div id="palette"></div>
<div id="sheet" class="open">
  <p><button id="first" disabled>Apply</button></p>
  <p><button id="second" style="display:none">Apply</button></p>
  <p><button id="third">Apply</button></p>
  <p><button id="icon" aria-label="Remove from group api"><svg width="10" height="10"></svg></button></p>
</div>
<div id="groupMembers"><button aria-label="Remove from group api"></button><button aria-label="Remove from group web"></button></div>
<div id="snacks"><div class="snack"><span>3 commands done.</span> <button>Undo</button></div><div class="snack"><span>Queued 3 commands.</span> <button>Cancel</button></div></div>
<div id="pages">
  <button type="button" class="btn tonal" id="planBtn"><svg class="ic sm" aria-hidden="true"><use href="#i-checklist"></use></svg><span>{plan}</span></button>
  <div class="list nlist" id="groupList"><div class="item linkrow"><button type="button" class="rowopen" id="openServices" aria-label="services, 2 projects · nodejs 22.21.0"></button><span class="grow"><b>services</b><span class="muted t-body" id="groupLine">{row}<span> · nodejs 22.21.0</span></span></span></div></div>
</div>
<ul id="backupDifferences"><li class="item" id="difference">{import}</li></ul>
<select id="scope"><option value="none">Only install</option><option value="global">Use globally</option></select>
<p id="text">Versions Install nodejs@22.20.0 May stand in the way Commands vfox install 22.20.0</p>
<script>
  window.pressed = [];
  for (const button of document.querySelectorAll("button")) button.addEventListener("click", () => window.pressed.push(button.id || button.textContent));
  document.getElementById("scope").addEventListener("change", () => (window.chosen = document.getElementById("scope").value));
</script>`)
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(page)) })
	tab, base := browserFor(t, mux)
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	p := &pages{tab: tab, base: base, wait: 1500 * time.Millisecond}
	if err := p.run(
		p.tap("apply", "#sheet", "Apply"),
		p.tap("take the project out", "#sheet", named("en", say("en", "projectGroupRemoveMember"), "api")),
		p.tapSnack("undo", `^\d+ commands? done\.$`, "Undo"),
		p.choose("use it everywhere", "#scope", "global"),
		p.holds("the choice to be made", `window.chosen === "global"`),
		p.reads("the first word of the text", `words(document.getElementById("text")).split(" ")[0]`, "Versions"),
		// The button that opens the plan is found by the label that a person reads, which the page draws twice.
		p.tap("open the plan, which counts what was added", "#pages", say("en", "planOpenPicked", "count", "2")),
		// The row of a group is found by the label that names it, and the line that it says is read once.
		p.tap("open the group", "#groupList", groupRow("services", 2, groupVersion)),
		p.reads("the line of the group", `words(document.getElementById("groupLine"))`, "2 projects · nodejs 22.21.0"),
		// The names of the projects that the sheet of a group lists are what is left of the labels that take them out of it.
		p.reads("the projects that the sheet of a group lists", memberNames(), asJSON([]string{"api", "web"})),
	); err != nil {
		t.Fatal(err)
	}
	// The preview of an import says the change of a group as the settings name the groups: where the page says it so, the flow takes it.
	if got, err := p.previewsTheGroup("en"); err != nil || got != importLine {
		t.Errorf("the preview of the import was read as %q (%v), want %q", got, err, importLine)
	}
	// And where it says what the file calls the field, as the page did before it named them, the flow says what it wants.
	if err := p.script(`document.getElementById("difference").textContent = "groups " + document.getElementById("difference").textContent.slice("Groups ".length)`)(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.previewsTheGroup("en"); err == nil || !strings.Contains(err.Error(), `want "Groups services: "`) {
		t.Errorf("a preview that says the field of the file where the page names it was taken, or said as %v", err)
	}
	if err := p.script(`document.getElementById("difference").remove()`)(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.previewsTheGroup("en"); err == nil || !strings.Contains(err.Error(), "lists 0 changes") {
		t.Errorf("a preview that lists no change was taken, or said as %v", err)
	}
	// What is read is said with what the page said, and what was wanted.
	err := p.reads("the text", `words(document.getElementById("text")).slice(0, 12)`, "Versions")()
	if err == nil || !strings.Contains(err.Error(), `the text says "Versions Ins", want "Versions"`) {
		t.Errorf("a text that is not the one that is wanted was said as %v", err)
	}
	pressed, err := chromedp.Run(tab, chromedp.Evaluate[[]string](`window.pressed`))
	if err != nil {
		t.Fatal(err)
	}
	// The one that is enabled and shown, the icon button by its label, the button of the snack bar that says the words, the button
	// of the count that is read once, and the row that its label names.
	if got, want := strings.Join(pressed, ","), "third,icon,Undo,planBtn,openServices"; got != want {
		t.Errorf("the steps pressed %q, want %q", got, want)
	}

	// What is not there is waited for, and then said, with what the page showed.
	err = p.tap("press what is not there", "#sheet", "Delete group")()
	for _, want := range []string{`the button "Delete group" in #sheet, to press what is not there`, "the page is /", "the sheet says: Apply Apply"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("a button that is not there was said as %v, which lacks %q", err, want)
		}
	}
	if err := p.tapSnack("undo what ended", `^1 command done\.$`, "Undo")(); err == nil || !strings.Contains(err.Error(), "the snack bars say: 3 commands done. Undo | Queued 3 commands. Cancel") {
		t.Errorf("a snack bar that is not there was said as %v", err)
	}
	if err := p.holds("the choice to be none", `window.chosen === "none"`)(); err == nil || !strings.Contains(err.Error(), "the choice to be none does not hold") {
		t.Errorf("a choice that does not hold was said as %v", err)
	}

	// The text has what it is to have, one after the other.
	if err := p.readsInOrder("the text", `words(document.getElementById("text"))`, "Versions", "Install nodejs@22.20.0", "May stand in the way", "Commands", "install", "22.20.0")(); err != nil {
		t.Error(err)
	}
	err = p.readsInOrder("the text", `words(document.getElementById("text"))`, "Commands", "Versions")()
	if err == nil || !strings.Contains(err.Error(), `which has "Versions" but not after what is to come before it`) {
		t.Errorf("the text that has its phrases in another order was said as %v", err)
	}
	err = p.readsInOrder("the text", `words(document.getElementById("text"))`, "Undo")()
	if err == nil || !strings.Contains(err.Error(), `which has no "Undo"`) {
		t.Errorf("the text that lacks a phrase was said as %v", err)
	}
}

// The words of an element are what a person reads of it. A count that rolls, which the page draws twice (the words whole in a text
// that is transparent and is read aloud, and again in the counter that the eye follows), is read once, as the label that it is, on
// a button, in the line of a row and in a heading; what the browser reads of the rest (the breaks between blocks, the case that is
// drawn, what is not shown) is what the words read; what runs in a part that is left out goes on running; and the page is left as
// it was found.
func TestTheWordsOfAnElementAreWhatAPersonReadsOfIt(t *testing.T) {
	page := strings.NewReplacer(
		"{styles}", pageStyles(t),
		"{plan}", countedMarkup("Plan (2)", "2"),
		"{row}", countedMarkup("2 projects", "2"),
		"{open}", countedMarkup("Open (3)", "3"),
		"{resolved}", countedMarkup("Resolved (12)", "12"),
	).Replace(`<!doctype html><title>words</title><link rel="icon" href="data:,">
<style>
{styles}
@keyframes turn { to { transform: rotate(360deg) } }
#spinner { display: inline-block; animation: turn 4s linear infinite }
</style>
<div id="pages">
  <button type="button" class="btn tonal" id="planBtn"><svg class="ic sm" aria-hidden="true"><use href="#i-checklist"></use></svg><span>{plan}</span></button>
  <div class="list nlist"><div class="item linkrow"><span class="grow"><b>services</b><span class="muted t-body" id="groupLine">{row}<span> · nodejs 22.21.0</span></span></span></div></div>
  <div class="grouphead"><h2 class="sectionlabel" id="open">{open}</h2></div>
  <div class="grouphead"><h2 class="sectionlabel"><button type="button" class="btn text foldbtn" aria-expanded="false" id="fold"><span>{resolved}</span><svg class="ic sm" aria-hidden="true"></svg></button></h2></div>
</div>
<section id="plain"><div>one</div><div>two</div><p style="text-transform: uppercase">shout</p><p style="display: none">not shown</p><p style="visibility: hidden">not seen</p> and <em>so on</em></section>
<p id="decoration">Done<span aria-hidden="true" style="color: red"> (not read)</span> <span id="spinner" aria-hidden="true">busy</span> <span aria-hidden="true" style="visibility: visible">seen</span></p>
<script>
  window.pressed = [];
  for (const button of document.querySelectorAll("button")) button.addEventListener("click", () => window.pressed.push(button.id));
</script>`)
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(page)) })
	tab, base := browserFor(t, mux)
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	p := &pages{tab: tab, base: base, wait: 1500 * time.Millisecond}
	read := func(expression string) string {
		t.Helper()
		got, err := evaluate[string](p, ofPage(expression))
		if err != nil {
			t.Fatalf("reading %s: %v", expression, err)
		}
		return got
	}
	// What the browser reads of an element, with nothing left out of it (innerText, each run of blanks one space).
	plain := func(element string) string {
		t.Helper()
		return read(`(` + element + `.innerText).replace(/\s+/g, " ").trim()`)
	}
	// The page as it was drawn, before anything of it was read: what the reads below leave of it is compared with this at the end.
	drawn := read(`document.documentElement.outerHTML`)

	for _, one := range []struct{ id, label string }{
		{"planBtn", "Plan (2)"}, {"groupLine", "2 projects · nodejs 22.21.0"}, {"open", "Open (3)"}, {"fold", "Resolved (12)"},
	} {
		element := fmt.Sprintf(`document.getElementById(%q)`, one.id)
		if got := read(`words(` + element + `)`); got != one.label {
			t.Errorf("a person reads %q in #%s, and its words are %q", one.label, one.id, got)
		}
		// What the words leave out is there: the browser reads the count twice, and the test page draws it as the page does.
		if got := plain(element); got == one.label {
			t.Errorf("the browser reads %q in #%s, which is what a person reads: the count is not drawn twice, and the words have nothing to leave out", got, one.id)
		}
	}
	// The controls that hold a count are found by what a person reads on them.
	if err := p.run(
		p.tap("open the plan", "#pages", "Plan (2)"),
		p.tap("unfold what is resolved", "#pages", "Resolved (12)"),
		p.holds("the two buttons to have been pressed, each once", `window.pressed.join() === "planBtn,fold"`),
	); err != nil {
		t.Error(err)
	}

	// What innerText does to the rest is what the words do: the blocks are told apart, the case is the one that is drawn, and what is
	// not shown is not read. A part that is hidden from assistive technology is not read, and what it says is the browser's alone.
	const rest = "one two SHOUT and so on"
	if got := read(`words(document.getElementById("plain"))`); got != rest {
		t.Errorf("the words of a text with no part that is hidden from assistive technology are %q, want %q", got, rest)
	}
	if got := plain(`document.getElementById("plain")`); got != rest {
		t.Errorf("the browser reads %q of the text that has none, want %q", got, rest)
	}
	if got := read(`words(document.getElementById("decoration"))`); got != "Done" {
		t.Errorf("the words of a line with parts that are hidden from assistive technology are %q, want %q", got, "Done")
	}
	if got := plain(`document.getElementById("decoration")`); got != "Done (not read) busy seen" {
		t.Errorf("the browser reads %q of the line with those parts, want it all", got)
	}
	if got := read(`words(null) + "|" + words(document.querySelector("svg"))`); got != "|" {
		t.Errorf("the words of what is not an element with text are %q, want none", got)
	}

	// What runs in a part that is left out goes on: the animation is the one that ran, and has not begun again, as it would have where
	// the part was made not to be drawn for the length of the read.
	if err := p.holds("the animation of a part that is left out to go on while the words are read", `(() => {
		const running = document.getElementById("spinner").getAnimations()[0];
		if (!running) return false;
		const was = running.currentTime;
		words(document.getElementById("decoration"));
		const now = document.getElementById("spinner").getAnimations()[0];
		return now === running && now.playState === "running" && now.currentTime >= was;
	})()`)(); err != nil {
		t.Error(err)
	}
	// And the page is as it was drawn, the styles of the parts that were left out too (one has a style of its own, which is a visibility):
	// all that was read above, the words of the whole page as well, left nothing of the reading in it.
	read(`words(document.body)`)
	if now := read(`document.documentElement.outerHTML`); now != drawn {
		// The page is long: what is said is the place where the two begin to differ.
		at := 0
		for at < len(drawn) && at < len(now) && drawn[at] == now[at] {
			at++
		}
		around := func(page string) string { return page[max(0, at-80):min(len(page), at+80)] }
		t.Errorf("reading the words changed the page, at %d: ...%s...\nbecame ...%s...", at, around(drawn), around(now))
	}
}

// The count of the fake pages of the tests is the one that the page makes: the sources of the page still write the elements and the
// styles that countedMarkup writes, so that a change of the markup of a count that rolls is a change of what these tests read.
func TestTheCountedLabelOfTheTestsIsTheOneThatThePageMakes(t *testing.T) {
	for file, wanted := range map[string][]string{
		"count-text.ts": {
			`<span class="countspoken">${text}</span><span aria-hidden="true">${before}`,
			`<span class="countnum" ${counted(number)}></span>`,
		},
		"motion.ts": {
			`position: "absolute", width: "1px", height: "1px", overflow: "hidden", clipPath: "inset(50%)", whiteSpace: "nowrap"`,
			`this.digits.setAttribute("aria-hidden", "true")`,
			`display: "inline-flex", fontVariantNumeric: "tabular-nums"`,
			`position: "relative", display: "inline-block", textAlign: "center", width: isDigit(char) ? "1ch" : ""`,
			`Object.assign(glyph.style, { display: "block" }`,
		},
	} {
		source := string(repository(t, "mygo", "web", "src", file))
		for _, want := range wanted {
			if !strings.Contains(source, want) {
				t.Errorf("%s does not have %q, which countedMarkup of these tests writes as the page does", file, want)
			}
		}
	}
	// The markup that the tests write is what the sources say: the words are whole in the first text, and the second is hidden.
	got := countedMarkup("Plan (12)", "12")
	for _, want := range []string{`<span class="countspoken">Plan (12)</span>`, `<span aria-hidden="true">Plan (<span class="countnum">`, `>12</span><span aria-hidden="true" style="display:inline-flex`, `)</span>`} {
		if !strings.Contains(got, want) {
			t.Errorf("the count of the tests is %s, which lacks %q", got, want)
		}
	}
}

// The preview of an import says a change of a group as the settings name the groups, in each language, and the flows take the line
// apart by the words of the catalogue (backupSet), not by the field that the file holds.
func TestThePreviewOfAnImportSaysAGroupByTheNameThatTheSettingsGiveGroups(t *testing.T) {
	for language, want := range map[string][2]string{"en": {"Groups services: ", " → "}, "zh": {"分组 services：", " → "}} {
		if lead, arrow := groupLine(language, "services"); lead != want[0] || arrow != want[1] {
			t.Errorf("a change of a group begins %q and has %q between the two sides in %s, want %q and %q", lead, arrow, language, want[0], want[1])
		}
	}
}
