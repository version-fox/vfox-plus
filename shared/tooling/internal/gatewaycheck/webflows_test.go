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
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The words of the page are said with their holes filled, and a word that the catalogues of the flows lack is a mistake of the
// flow that says it.
func TestTheFlowsSayTheWordsOfThePageWithTheirHolesFilled(t *testing.T) {
	if got := named("en", say("en", "planPick"), "nodejs"); got != "Add to plan: nodejs" {
		t.Errorf("the label of the button that adds nodejs to the plan is %q", got)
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

// The steps find a control as a person does, by its words or by the label that names it, among those that are shown and not
// disabled, in the part of the page that they are told; and a step that fails says what the page showed.
func TestTheStepsFindTheControlThatHasTheLabel(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><title>flows</title><link rel="icon" href="data:,">
<div id="palette"></div>
<div id="sheet" class="open">
  <p><button id="first" disabled>Apply</button></p>
  <p><button id="second" style="display:none">Apply</button></p>
  <p><button id="third">Apply</button></p>
  <p><button id="icon" aria-label="Remove from group: api"><svg width="10" height="10"></svg></button></p>
</div>
<div id="snacks"><div class="snack"><span>3 commands done.</span> <button>Undo</button></div><div class="snack"><span>Queued 3 commands.</span> <button>Cancel</button></div></div>
<select id="scope"><option value="none">Only install</option><option value="global">Use globally</option></select>
<p id="text">Versions Install nodejs@22.20.0 May stand in the way Commands vfox install 22.20.0</p>
<script>
  window.pressed = [];
  for (const button of document.querySelectorAll("button")) button.addEventListener("click", () => window.pressed.push(button.id || button.textContent));
  document.getElementById("scope").addEventListener("change", () => (window.chosen = document.getElementById("scope").value));
</script>`))
	})
	tab, base := browserFor(t, mux)
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	p := &pages{tab: tab, base: base, wait: 1500 * time.Millisecond}
	if err := p.run(
		p.tap("apply", "#sheet", "Apply"),
		p.tap("take the project out", "#sheet", "Remove from group: api"),
		p.tapSnack("undo", `^\d+ commands? done\.$`, "Undo"),
		p.choose("use it everywhere", "#scope", "global"),
		p.holds("the choice to be made", `window.chosen === "global"`),
		p.reads("the first word of the text", `words(document.getElementById("text")).split(" ")[0]`, "Versions"),
	); err != nil {
		t.Fatal(err)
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
	// The one that is enabled and shown, the icon button by its label, and the button of the snack bar that says the words.
	if got, want := strings.Join(pressed, ","), "third,icon,Undo"; got != want {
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
