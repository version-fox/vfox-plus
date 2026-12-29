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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
)

// The flows of what the web interface got last, which `web-check` drives in Chrome as a person does:
//
//   - the command palette opens the plan, in English and in Chinese;
//   - the plan: a plugin of the registry is added to it, the sheet of the plan previews what would be done and what may stand
//     in the way, the plan is applied, its commands end, and it is undone;
//   - the newest release: where GitHub cannot be reached the settings say nothing of it, and where a newer release has notes
//     made of markup, the sheet of the notes shows them as plain text and nothing of them runs;
//   - the groups of projects: two are made, with projects and a version, and the first, deleted, is put back whole, in its place;
//   - the backup: the settings are exported to a file, a group is changed, and the file is imported, with the difference that it
//     makes shown first, and undone.
//
// Each step waits for what a person waits for, the words on a button or on a line of the page, and presses the button that
// has them; the page is found by its words and by the few identifiers that its own scripts use, and not by the shape of its
// markup. A step that fails says which it was and what the page showed instead.

// words are what the page says in these flows, by the key of its catalogues (mygo/web/src/i18n-en.ts and i18n-zh.ts), in each
// language: TestTheFlowsReadThePageInItsOwnWords holds them to the catalogues, so that a word that changes there is found here
// before a flow times out waiting for it. A word with {holes} is said with say.
var words = map[string]map[string]string{
	"en": {
		"paletteOpen": "Search", "paletteGroupCommands": "Commands",
		"planTitle": "Preview a plan", "planPick": "Add to plan", "namedAction": "{action} {name}", "planOpenPicked": "Plan ({count})",
		"planUseGlobal": "Use globally", "planPreview": "Preview", "planApply": "Apply",
		"planVersions": "Versions", "planUses": "In effect", "planConflicts": "May stand in the way", "planCommands": "Commands",
		"planVersionInstall": "Install {name}", "planVersionHave": "{name} is installed; skipped",
		"planConflictLinked": "{sdk}@{version} is a link to {path}.",
		"planQueuedMany":     "Queued {n} commands.", "planDoneOne": "1 command done.", "planDoneMany": "{n} commands done.",
		"planUndoneNothing": "Nothing was left to undo.",
		"actionUndo":        "Undo", "cancel": "Cancel", "close": "Close", "install": "Install", "uninstall": "Uninstall",
		"projectGroupNew": "New group", "projectGroupCreate": "Create", "projectGroupAddProject": "Add project",
		"projectGroupSetVersion": "Set version", "projectGroupApply": "Use in the group", "projectGroupDelete": "Delete group",
		"projectGroupDeleted": "Deleted group {name}.", "projectGroupRemoveMember": "Remove from group", "projectGroupLeft": "{project} left {group}.",
		"projectGroupOne": "1 project", "projectGroupMany": "{n} projects", "projectGroupUsedMany": "{sdk}@{version} is used in {n} projects.",
		// The preview of an import says a change of the groups as "Groups services: …", by the name that the settings give them
		// (backup.ts: differenceName), and not by the field that the file has ("groups").
		"projectGroups": "Groups", "backupSet": "{what}: {was} → {now}",
		"backupExportAction": "Export", "backupPreviewTitle": "Import these changes?", "backupApply": "Apply", "backupApplied": "Settings imported.",
		"updateAvailable": "Update {version} available", "updateUpToDate": "Up to date", "updateNotesTitle": "What's new in {version}",
		"updateCurrent": "Current version {version}",
	},
	"zh": {
		"paletteOpen": "搜索", "paletteGroupCommands": "命令", "planTitle": "预演安装计划", "cancel": "取消",
		"projectGroups": "分组", "backupSet": "{what}：{was} → {now}",
	},
}

// say is what the page says in the language for the key, with each {hole} of the words filled with what follows its name.
func say(language, key string, holes ...string) string {
	text, found := words[language][key]
	if !found {
		panic(fmt.Sprintf("no word %q in %s", key, language))
	}
	for i := 0; i+1 < len(holes); i += 2 {
		text = strings.ReplaceAll(text, "{"+holes[i]+"}", holes[i+1])
	}
	return text
}

// named is what the page calls a button that acts on a thing, as the label that names it for a screen reader: "Add to plan nodejs",
// the action and the name with a space between, as the desktop names the buttons of its rows.
func named(language, action, name string) string {
	return say(language, "namedAction", "action", action, "name", name)
}

// lead is what the words say before their first {hole}: the part of a sentence that is the same whatever it is about.
func lead(language, key string) string { //nolint:unparam // As say and named, which take the language of the page.
	return strings.TrimSpace(strings.SplitN(words[language][key], "{", 2)[0])
}

// ---- the steps that find what a person finds

// finder is what the expressions of the flows have of the page: the words on an element, the control that has a label in a
// part of the page (the words on it, or the label that names it where it has none, as an icon button has), and the snack bar
// whose words match a pattern.
//
// The words on an element are what a person reads of it: its rendered text (innerText, which leaves out what is not shown and
// has the line breaks and the case of what is), each run of blanks made one space, and nothing of what is hidden from assistive
// technology (aria-hidden="true"). A text that says a count that rolls (countedText of the page) is drawn twice: whole, in a
// transparent text that is read aloud, and again in the pieces that the eye follows, which a reader of the screen does not hear;
// the page means one of them, and innerText reads both ("Plan (2) Plan ( 2 2 )"). The parts that have text and are hidden from
// assistive technology are made invisible, which innerText leaves out, for the length of the read, and are put back as they
// were, their style attribute too, before the script goes on (nothing is drawn in between, and `visibility`, unlike `display`,
// ends no animation that runs in them). The style is written and put back as the attribute, and not through the CSSOM
// (style.setProperty), which leaves an empty style="" in a part that had none. The parts that have no text, as an icon has
// none, are not touched. Only the parts below the element are left out: the element itself, and an ancestor of it that is hidden
// from assistive technology, do not change what it reads (find does not look at either).
const finder = `
	const words = (e) => {
		const hidden = [...(e?.querySelectorAll?.('[aria-hidden="true"]') ?? [])].filter((part) => part.textContent.trim() !== "");
		const styles = hidden.map((part) => part.getAttribute("style"));
		hidden.forEach((part, at) => part.setAttribute("style", (styles[at] ? styles[at] + ";" : "") + "visibility:hidden!important"));
		try {
			return (e?.innerText ?? "").replace(/\s+/g, " ").trim();
		} finally {
			hidden.forEach((part, at) => (styles[at] === null ? part.removeAttribute("style") : part.setAttribute("style", styles[at])));
		}
	};
	const controls = 'button, a[href], [role="option"], [role="menuitem"]';
	const find = (scope, label) => {
		for (const box of document.querySelectorAll(scope)) {
			for (const e of [box, ...box.querySelectorAll(controls)]) {
				if (e.matches(controls) && e.getClientRects().length > 0 && !e.disabled && (words(e) === label || e.getAttribute("aria-label") === label)) return e;
			}
		}
		return null;
	};
	const snack = (pattern) => [...document.querySelectorAll("#snacks .snack")].find((bar) => new RegExp(pattern).test(words(bar.querySelector("span"))));
	const said = (pattern) => words(snack(pattern)?.querySelector("span"));
`

// overlays is what the expressions of the flows say of what lies over the page, as the person sees it: the palette, the sheet,
// the menu, the snack bars and the error. They are in seen, a list of what the page showed.
const overlays = `
	const open = (id) => document.getElementById(id)?.classList.contains("open");
	const seen = ["the page is " + (location.hash || "/")];
	if (open("palette")) seen.push("the palette says: " + words(document.getElementById("paletteBody")).slice(0, 300));
	if (open("sheet")) seen.push("the sheet says: " + words(document.getElementById("sheet")).slice(0, 500));
	if (open("menu")) seen.push("the menu says: " + words(document.getElementById("menu")).slice(0, 300));
	const bars = [...document.querySelectorAll("#snacks .snack")].map(words);
	if (bars.length) seen.push("the snack bars say: " + bars.join(" | "));
	const refused = words(document.getElementById("error"));
	if (refused) seen.push("the error says: " + refused);
`

// inPage is the expression that runs the statements in the page, with the helpers of finder; they end with a return.
func inPage(statements string) string { return "(() => {" + finder + statements + "})()" }

// ofPage is the expression that has the value of the expression, which has the helpers of finder.
func ofPage(expression string) string { return inPage("return (" + expression + ");") }

// shown says what the page shows, in a few words, with what the expressions add to it: each is an expression, with the
// helpers of finder, whose value is a text, left out where it is empty.
func (p *pages) shown(extra ...string) string {
	statements := overlays
	for _, expression := range extra {
		statements += fmt.Sprintf("{ const more = %s; if (more) seen.push(more); }", expression)
	}
	said, err := evaluate[string](p, inPage(statements+`return seen.join("; ");`))
	if err != nil {
		return fmt.Sprintf("the page could not be read (%v)", err)
	}
	return said
}

// poll runs the expression until it is true, as long as a page may take, and says what the page showed where it never was.
func (p *pages) poll(what, expression string, extra ...string) error {
	for deadline := time.Now().Add(p.wait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if ready, err := evaluate[bool](p, ofPage(expression)); err == nil && ready {
			return nil
		}
	}
	return fmt.Errorf("timed out waiting for %s; %s", what, p.shown(extra...))
}

// sees waits for the expression to be true: the page shows what the next step needs.
func (p *pages) sees(what, expression string, extra ...string) step {
	return func() error { return p.poll(what, expression, extra...) }
}

// tap waits for the control that has the label in the part of the page that the selector names, and presses it: the button
// that a person reads on the page, where it is, and enabled. what says what for.
func (p *pages) tap(what, scope, label string) step {
	press := fmt.Sprintf(`(() => { const control = find(%q, %q); if (!control) return false; control.click(); return true; })()`, scope, label)
	return func() error {
		return p.poll(fmt.Sprintf("the button %q in %s, to %s", label, scope, what), press)
	}
}

// tapSnack presses the button of the snack bar whose words match the pattern (a regular expression of JavaScript), as the Undo
// of what was done, which a snack bar offers for a few seconds.
func (p *pages) tapSnack(what, pattern, label string) step {
	press := fmt.Sprintf(`(() => { const button = [...(snack(%q)?.querySelectorAll("button") ?? [])].find((one) => words(one) === %q); if (!button) return false; button.click(); return true; })()`, pattern, label)
	return func() error {
		return p.poll(fmt.Sprintf("the button %q of the snack bar that says /%s/, to %s", label, pattern, what), press)
	}
}

// choose picks the option of a list of choices, once the list has it, as a person does with a list: the choice, and the event
// that tells the page of it.
func (p *pages) choose(what, selector, value string) step {
	pick := fmt.Sprintf(`(() => { const field = document.querySelector(%q); if (!field || ![...field.options].some((one) => one.value === %q)) return false;
		field.value = %q; field.dispatchEvent(new Event("change", {bubbles: true})); return field.value === %q; })()`, selector, value, value, value)
	return func() error { return p.poll(fmt.Sprintf("the choice %q in %s, to %s", value, selector, what), pick) }
}

// holds fails unless the expression is true now, and says what the page showed then.
func (p *pages) holds(what, expression string, extra ...string) step {
	return func() error {
		if held, err := evaluate[bool](p, ofPage(expression)); err != nil || !held {
			return fmt.Errorf("%s does not hold (%v); %s", what, err, p.shown(extra...)) //nolint:errorlint // err is nil where the expression is false
		}
		return nil
	}
}

// reads fails unless the expression, whose value is a text, says what is wanted.
func (p *pages) reads(what, expression, want string) step {
	return func() error {
		got, err := evaluate[string](p, ofPage(expression))
		if err != nil {
			return fmt.Errorf("%s could not be read: %w", what, err)
		}
		if got != want {
			return fmt.Errorf("%s says %q, want %q; %s", what, got, want, p.shown())
		}
		return nil
	}
}

// readsInOrder fails unless the text that the expression gives has each of the phrases, one after the other.
func (p *pages) readsInOrder(what, expression string, phrases ...string) step {
	return func() error {
		got, err := evaluate[string](p, ofPage(expression))
		if err != nil {
			return fmt.Errorf("%s could not be read: %w", what, err)
		}
		rest := got
		for _, phrase := range phrases {
			at := strings.Index(rest, phrase)
			if at < 0 {
				if strings.Contains(got, phrase) {
					return fmt.Errorf("%s says %q, which has %q but not after what is to come before it", what, got, phrase)
				}
				return fmt.Errorf("%s says %q, which has no %q", what, got, phrase)
			}
			rest = rest[at+len(phrase):]
		}
		return nil
	}
}

// report says what the page says, in the report of the run, for those who read what a run saw.
func (p *pages) report(what, expression string) step {
	return func() error {
		said, err := evaluate[string](p, ofPage(expression))
		if err != nil {
			return fmt.Errorf("%s could not be read: %w", what, err)
		}
		appsession.Report("%s: %s", what, said)
		return nil
	}
}

// fetched is what the application answers to the page for a path, as the page asks it, with its session: the body, or a status
// that is not 200 as an error.
func (p *pages) fetched(path string) (string, error) {
	answer, err := chromedp.Run(p.tab, chromedp.Evaluate[string](fmt.Sprintf(
		`fetch(%q, {credentials: "same-origin"}).then(async (r) => r.status === 200 ? await r.text() : "status " + r.status + " " + await r.text())`, path), chromedp.EvalAwaitPromise))
	if err != nil {
		return "", fmt.Errorf("asking %s: %w", path, err)
	}
	if strings.HasPrefix(answer, "status ") {
		return "", fmt.Errorf("%s answered %s", path, answer)
	}
	return answer, nil
}

// group is a group of projects as GET /api/groups gives it.
type group struct {
	Name     string `json:"name"`
	Projects []struct {
		Path string `json:"path"`
		Name string `json:"name"`
	} `json:"projects"`
	Versions map[string]string `json:"versions"`
}

// names are the names of the projects of the group, in their order.
func (g group) names() []string {
	names := make([]string, len(g.Projects))
	for i, project := range g.Projects {
		names[i] = project.Name
	}
	return names
}

// groups is what the application keeps of the groups, in their order: the groups, and the answer as a text that compares, the
// same for two answers that say the same.
func (p *pages) groups() (all []group, text string, err error) {
	answer, err := p.fetched("/api/groups")
	if err != nil {
		return nil, "", err
	}
	var read struct {
		Groups []group `json:"groups"`
	}
	if err := json.Unmarshal([]byte(answer), &read); err != nil {
		return nil, "", fmt.Errorf("/api/groups answered %q: %w", answer, err)
	}
	var generic any
	_ = json.Unmarshal([]byte(answer), &generic)
	again, _ := json.Marshal(generic)
	return read.Groups, string(again), nil
}

// groupsBecome waits for the application to keep the groups that the text is, as p.groups gives it: a change that the page
// asked for is made when the application has answered, which a step that read the page may come before.
func (p *pages) groupsBecome(what, want string) error {
	var text string
	for deadline := time.Now().Add(p.wait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		var err error
		if _, text, err = p.groups(); err == nil && text == want {
			return nil
		}
	}
	return fmt.Errorf("timed out waiting for the application to keep %s:\n    it keeps %s\n    want      %s", what, text, want)
}

// ---- GitHub, which the application asks for its newest release

// releases plays GitHub as the application asks it for the newest release of vfox+ (VFOX_PLUS_E2E_UPDATE_API): it cannot be
// reached until a release is published, as it cannot from a computer that is offline, and then it answers that release as the
// API of GitHub does. Nothing is asked of the real one, whatever the network of the computer that runs the check.
type releases struct {
	server *httptest.Server

	mu     sync.Mutex
	answer []byte // the newest release, nothing while GitHub cannot be reached.
	asked  int    // how many times the application asked.
}

func newReleases() *releases {
	r := &releases{}
	r.server = httptest.NewServer(http.HandlerFunc(r.serve))
	return r
}

// address is where the application asks for the newest release.
func (r *releases) address() string {
	return r.server.URL + "/repos/version-fox/vfox-plus/releases/latest"
}

func (r *releases) close() { r.server.Close() }

func (r *releases) serve(writer http.ResponseWriter, _ *http.Request) {
	r.mu.Lock()
	r.asked++
	answer := r.answer
	r.mu.Unlock()
	if answer == nil {
		// A computer that is offline gets no answer: the connection is cut.
		if conn, _, err := http.NewResponseController(writer).Hijack(); err == nil {
			_ = conn.Close()
			return
		}
		http.Error(writer, "no route to github", http.StatusBadGateway)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.Write(answer)
}

// offline makes GitHub unreachable.
func (r *releases) offline() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.answer = nil
}

// publish makes the release the newest one.
func (r *releases) publish(tag, page, notes string) error {
	answer, err := json.Marshal(map[string]any{"tag_name": tag, "name": tag, "html_url": page, "body": notes, "assets": []any{}})
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.answer = answer
	return nil
}

// questions is how many times the application was asked so far.
func (r *releases) questions() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked
}

// The release that the flow of the notes publishes, and its notes: markup in every shape that could run, which the sheet of the
// notes must show as the text that it is. A heading and a bullet are told apart by their marks, and nothing else is.
const (
	newerTag   = "v9.9.9"
	newerPage  = "https://github.com/version-fox/vfox-plus/releases/tag/v9.9.9"
	newerNotes = "## What's new\n\n" +
		"- Plans can be previewed before they run\n" +
		"- <script>window.__ran = 1</script>\n" +
		"* <img src=\"x\" onerror=\"window.__ran = 2\">\n" +
		"+ [a link](javascript:window.__ran=3)\n\n" +
		"<svg onload=\"window.__ran = 4\"></svg> and **bold** text"
)

// newerLines are the lines of the notes as the sheet shows them, one each, the marks of a heading and of a bullet left out.
var newerLines = []string{
	"What's new",
	"Plans can be previewed before they run",
	"<script>window.__ran = 1</script>",
	"<img src=\"x\" onerror=\"window.__ran = 2\">",
	"[a link](javascript:window.__ran=3)",
	"<svg onload=\"window.__ran = 4\"></svg> and **bold** text",
}

// ---- the console

// mark is how many errors the console has kept so far, for since.
func (c *consoleWatch) mark() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.found)
}

// since are the errors that the tabs wrote after the mark.
func (c *consoleWatch) since(mark int) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.found[min(mark, len(c.found)):]...)
}

// quiet says that the console of the browser kept no error since the mark: what the flow did caused no failed request and no
// error of the page, which the run says at its end of every flow together, and this says of one.
func (w *webCheck) quiet(what string, mark int) error {
	if found := w.console.since(mark); len(found) > 0 {
		return fmt.Errorf("the console has errors from %s:\n    %s", what, strings.Join(found, "\n    "))
	}
	return nil
}

// ---- the command palette

// paletteQuery is what a person types to find the plan in each language: a word of its name.
var paletteQuery = map[string]string{"en": "plan", "zh": "预演"}

// palette opens the plan from the command palette: its entry is found among the commands by the words of its name, in the
// language of the page, and opens the sheet of the plan over the registry.
func (w *webCheck) palette(tab context.Context, language string) error {
	if err := w.load(tab, "overview", language, false); err != nil {
		return err
	}
	p := w.pages(tab)
	title, commands := say(language, "planTitle"), say(language, "paletteGroupCommands")
	sheetOpen := `document.getElementById("sheet").classList.contains("open")`
	return p.run(
		p.tap("open the command palette", "#paletteRail, #paletteTop", say(language, "paletteOpen")),
		p.sees("the palette to open, with the focus in its field", `document.getElementById("palette").classList.contains("open") && document.activeElement?.id === "paletteInput"`),
		p.fill("#paletteInput", paletteQuery[language]),
		p.sees("the entry "+title+" among the commands", fmt.Sprintf(`words(find("#palette", %q)?.closest('[role="group"]')?.querySelector(".sectionlabel")) === %q`, title, commands)),
		p.tap("choose the entry of the plan", "#palette", title),
		p.sees("the sheet of the plan over the registry", `location.hash.startsWith("#/registry") && `+sheetOpen+` && !!document.getElementById("planText")`),
		p.reads("the title of the sheet", `document.getElementById("sheetTitle").textContent`, title),
		p.holds("the palette to have closed", `!document.getElementById("palette").classList.contains("open")`),
		p.tap("close the sheet of the plan", "#sheet", say(language, "cancel")),
		p.sees("the sheet to close", `!`+sheetOpen),
	)
}

// ---- the plan

// planned is the version that the flow of the plan installs: one that the machine of every official plugin does not have, and
// that the flow of the installation did not install, so that the tasks of the plan are told from those.
const planned = "22.20.0"

// plan adds a plugin of the registry to the plan, previews it with a version that is a link (which may stand in the way),
// applies it, sees its commands end, and undoes it.
func (w *webCheck) plan(tab context.Context) error {
	const language = "en"
	if err := w.load(tab, "registry", language, false); err != nil {
		return err
	}
	p := w.pages(tab)
	mark := w.console.mark()
	version := "nodejs@" + planned
	// What the page says of the link: flutter has a version that is one, in the machine of every official plugin.
	link := say(language, "planConflictLinked", "sdk", "flutter", "version", "system", "path", "/opt/flutter")
	titled := func(operation string) string { return say(language, operation) + " " + version }
	taskDone := func(title string) string {
		return fmt.Sprintf(`[...document.querySelectorAll("#taskList .taskrow")].some((row) => words(row).includes(%q) && words(row).includes(%q))`, title, statusDone)
	}
	tasks := `[...document.querySelectorAll("#taskList .taskrow")].map(words).join(" | ")`
	queuedWords := `said("^Queued \\d+ commands?\\.$")`
	if err := p.run(
		p.sees("the plugins of the registry", `!!document.querySelector("#pluginList .pcard")`),
		p.tap("add nodejs to the plan", "#pluginList", named(language, say(language, "planPick"), "nodejs")),
		p.tap("open the plan, which counts what was added", "#pages", say(language, "planOpenPicked", "count", "1")),
		p.sees("the field of the plan, with the plugin that was added", `document.getElementById("planText")?.value === "nodejs"`),
		p.fill("#planText", version+"\nflutter@system"),
		p.choose("use the version everywhere", "#planScope", "global"),
		p.holds("the choice to be what the list says", fmt.Sprintf(`words(document.querySelector("#planScope").selectedOptions[0]) === %q`, say(language, "planUseGlobal"))),
		p.tap("preview the plan", "#sheet", say(language, "planPreview")),
		p.sees("the preview of the plan", `!!document.getElementById("planBody")`),
		// What the plan would do, in the order that the page says it: the versions, what is put in effect, what may stand in the
		// way, and the commands.
		p.readsInOrder("the preview", `words(document.getElementById("planBody"))`,
			say(language, "planVersions"), say(language, "planVersionInstall", "name", version),
			say(language, "planVersionHave", "name", "flutter@system"), say(language, "planUses"), "nodejs globally",
			say(language, "planConflicts"), link, say(language, "planCommands"), "install", planned),
		p.report("the preview of the plan says", `words(document.getElementById("planBody"))`),
		p.tap("apply the plan", "#sheet", say(language, "planApply")),
		p.sees("the commands to be queued, and the list of the tasks", `location.hash === "#/tasks" && `+queuedWords+` !== ""`),
	); err != nil {
		return err
	}
	var queued int
	said, err := evaluate[string](p, ofPage(queuedWords))
	if err != nil {
		return err
	}
	if _, err := fmt.Sscanf(said, "Queued %d command", &queued); err != nil || queued < 1 {
		return fmt.Errorf("the page says %q of the commands that it queued, which has no count (%v)", said, err) //nolint:errorlint // err is nil where the count is below one
	}
	done := say(language, "planDoneMany", "n", fmt.Sprint(queued))
	if queued == 1 {
		done = say(language, "planDoneOne")
	}
	donePattern := "^" + regexp.QuoteMeta(done) + "$"
	if err := p.run(
		// Every command ends well: the page counts those that succeeded.
		p.sees(fmt.Sprintf("all %d commands to end well, which the page says with %q", queued, done), `said(`+jsString(donePattern)+`) !== ""`, tasks),
		p.sees("the install of "+version+" in the list of the tasks", taskDone(titled("install")), tasks),
		p.tapSnack("undo the plan", donePattern, say(language, "actionUndo")),
		p.sees("the uninstall of "+version+" in the list of the tasks", taskDone(titled("uninstall")), tasks),
		p.holds("the page not to say that nothing was left to undo", fmt.Sprintf(`!words(document.getElementById("snacks")).includes(%q)`, say(language, "planUndoneNothing"))),
	); err != nil {
		return err
	}
	appsession.Report("the plan queued %d commands, which all ended well, and was undone", queued)
	return w.quiet("the plan", mark)
}

// jsString is the text as a string of JavaScript.
func jsString(text string) string { return asJSON(text) }

// asJSON is the value as the text that JSON.stringify gives of it in the page: markup is not escaped, as encoding/json does
// for a page of HTML that it would be put in.
func asJSON(value any) string {
	var out strings.Builder
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return strings.TrimSuffix(out.String(), "\n")
}

// ---- the newest release

// updateOffline asks for the newest release where GitHub cannot be reached, as a computer that is offline does: the
// application answers 200 with no version, the settings leave out the row of the version, and the console has no failed request.
func (w *webCheck) updateOffline(tab context.Context) error {
	w.github.offline()
	asked, mark := w.github.questions(), w.console.mark()
	if err := w.load(tab, "settings", "en", false); err != nil {
		return err
	}
	p := w.pages(tab)
	// The page has asked the application, and has what it answered: the request is in its timings once it has ended.
	answered := `performance.getEntriesByType("resource").some((entry) => entry.name.endsWith("/api/update"))`
	if err := p.run(
		p.sees("the About group of the settings", `!!document.getElementById("aboutCard")`),
		p.sees("the page to have the answer to its question of the newest release", answered),
		p.pause(settlePause),
	); err != nil {
		return err
	}
	if got := w.github.questions(); got <= asked {
		return fmt.Errorf("the application did not ask GitHub for the newest release (%d questions before the page was opened, %d after): "+
			"the page was answered from what it kept", asked, got)
	}
	// What the page was answered: 200, with no version, no notes and nothing newer.
	answer, err := p.fetched("/api/update")
	if err != nil {
		return err
	}
	var update struct {
		Version string   `json:"version"`
		Notes   []string `json:"notes"`
		Newer   bool     `json:"newer"`
	}
	if err := json.Unmarshal([]byte(answer), &update); err != nil || update.Version != "" || update.Newer || len(update.Notes) != 0 {
		return fmt.Errorf("/api/update answered %q where GitHub cannot be reached (%v), want 200 with no version, no notes and nothing newer", answer, err) //nolint:errorlint // err is nil where the answer is JSON with other values
	}
	// The About group keeps its other rows and says nothing of a version that is out, of the one that runs, or of what is new.
	absent := asJSON([]string{lead("en", "updateCurrent"), say("en", "updateUpToDate"), lead("en", "updateNotesTitle")})
	about := `words(document.getElementById("aboutList"))`
	if err := p.run(
		p.holds("the About group to have no row of the newest release", `!document.getElementById("aboutRelease")`, about),
		p.holds("the About group to say nothing of a version", fmt.Sprintf(`!%s.some((phrase) => %s.includes(phrase))`, absent, about), about),
	); err != nil {
		return err
	}
	appsession.Report("GitHub was asked %d time(s) while it could not be reached, and the settings show no row of a version", w.github.questions()-asked)
	return w.quiet("asking for the newest release where GitHub cannot be reached", mark)
}

// updateNotes asks for the newest release where GitHub has a newer one whose notes are markup, opens the sheet of the notes, and
// sees that they are shown as text: each line is what was written, nothing ran, and nothing was made of the markup.
func (w *webCheck) updateNotes(tab context.Context) error {
	if err := w.github.publish(newerTag, newerPage, newerNotes); err != nil {
		return err
	}
	mark := w.console.mark()
	if err := w.load(tab, "settings", "en", false); err != nil {
		return err
	}
	p := w.pages(tab)
	version := strings.TrimPrefix(newerTag, "v")
	row := `document.getElementById("aboutRelease")`
	return p.run(
		p.sees("the row of the newer release in the About group", `!!`+row, `words(document.getElementById("aboutList"))`),
		p.holds("the row to say which version runs", fmt.Sprintf(`new RegExp("^"+%s+" \\S+$").test(words(%s.querySelector("b")))`, jsString(lead("en", "updateCurrent")), row)),
		p.reads("what the row says of the newer release", `words(`+row+`.querySelector(".muted"))`, say("en", "updateAvailable", "version", version)),
		// What runs is told by a variable that every script of the notes would set; the page has not run any yet.
		p.script(`window.__ran = 0`),
		p.press("#aboutRelease"),
		p.sees("the sheet of the notes", `document.getElementById("sheet").classList.contains("open") && !!document.querySelector("#sheet #releaseNotes .noteline")`),
		p.reads("the title of the sheet", `document.getElementById("sheetTitle").textContent`, say("en", "updateNotesTitle", "version", version)),
		// Every line is the text that was written, in its order: the marks of a heading and of a bullet are all that was read of it.
		p.reads("the lines of the notes", `JSON.stringify([...document.querySelectorAll("#releaseNotes .noteline")].map((line) => line.textContent))`, asJSON(newerLines)),
		// Nothing was made of the markup: every element of the notes is a line or a gap, and none is a script, an image, a link or a
		// drawing; what would run did not, and the one link of the sheet is the one that the page makes, to the release.
		p.holds("the notes to hold lines and gaps and nothing else", `[...document.querySelectorAll("#releaseNotes *")].every((one) => one.matches(".noteline, .notegap"))`,
			`[...document.querySelectorAll("#releaseNotes *")].map((one) => one.tagName).join(" ")`),
		p.holds("nothing of the notes to have run", `window.__ran === 0`, `"window.__ran is " + window.__ran`),
		p.holds("the sheet to hold no image and no script", `!document.querySelector("#sheet img, #sheet script")`),
		p.holds("the link of the sheet to be the page of the release, opened in another tab",
			fmt.Sprintf(`(() => { const links = [...document.querySelectorAll("#sheet a[href]")]; return links.length === 1 && links[0].href === %q && links[0].target === "_blank" && links[0].rel.includes("noopener"); })()`, newerPage),
			`[...document.querySelectorAll("#sheet a[href]")].map((link) => link.href).join(" ")`),
		p.tap("close the notes", "#sheet", say("en", "close")),
		p.sees("the sheet to close", `!document.getElementById("sheet").classList.contains("open")`),
		func() error {
			appsession.Report("the notes of %s are %d lines of text on the sheet, and nothing of them ran", newerTag, len(newerLines))
			return w.quiet("reading the notes of a newer release", mark)
		},
	)
}

// ---- the groups of projects

// What the flow of the groups makes: two groups of the projects of the machine of every official plugin, the first with two
// projects and a version of Node.js, the second with one project; and, before them, a group that holds nothing (emptyGroup),
// which is deleted for good once it has been put back.
const (
	firstGroup, secondGroup                   = "services", "mobile"
	emptyGroup                                = "scratch"
	firstProject, secondProject, thirdProject = "payments-api", "legacy-services", "mobile-app"
	groupSdk, groupVersion                    = "nodejs", "22.21.0"
)

// groupRow is what the row of a group in the list says of it, for a screen reader: its name, how many projects it holds and the
// version that it keeps.
func groupRow(name string, projects int, version string) string {
	summary := say("en", "projectGroupMany", "n", fmt.Sprint(projects))
	if projects == 1 {
		summary = say("en", "projectGroupOne")
	}
	if version != "" {
		summary += " · " + groupSdk + " " + version
	}
	return name + ", " + summary
}

// groupRows is the expression that gives what the rows of the list of the groups say, in their order.
const groupRows = `JSON.stringify([...document.querySelectorAll("#groupList .rowopen")].map((row) => row.getAttribute("aria-label")))`

// memberNames is the expression that gives the names of the projects that the sheet of a group lists, in their order, as the
// labels of the buttons that take them out of the group say them: what is left of the label once its beginning, which is what
// named says with no name, is taken off.
func memberNames() string {
	prefix := named("en", say("en", "projectGroupRemoveMember"), "")
	return fmt.Sprintf(`JSON.stringify([...document.querySelectorAll("#groupMembers button[aria-label]")].map((button) => button.getAttribute("aria-label").slice(%s.length)))`, jsString(prefix))
}

// groups makes a group that holds nothing and then two groups of projects, so that the empty one is the first of three (see
// emptyGroupFirst); sets a version in the first of the two, deletes it and puts it back with the button that the page offers, and
// sees that what the application keeps is what it kept: the projects of the group in their order, its version, and its place
// before the other.
func (w *webCheck) groups(tab context.Context) error {
	const language = "en"
	if err := w.load(tab, "projects", language, false); err != nil {
		return err
	}
	p := w.pages(tab)
	mark := w.console.mark()
	en := func(key string, holes ...string) string { return say(language, key, holes...) }
	closed := `!document.getElementById("sheet").classList.contains("open")`
	makeGroup := func(name string, projects ...string) []step {
		steps := []step{
			p.tap("make a group", "#pages", en("projectGroupNew")),
			p.sees("the field for the name of the group", `!!document.getElementById("groupName")`),
			p.fill("#groupName", name),
			p.tap("create the group", "#sheet", en("projectGroupCreate")),
			p.sees("the sheet of the group "+name, fmt.Sprintf(`document.getElementById("sheetTitle").textContent === %q && !!find("#sheet", %q)`, name, en("projectGroupAddProject"))),
		}
		for _, project := range projects {
			steps = append(steps,
				p.tap("add a project to the group "+name, "#sheet", en("projectGroupAddProject")),
				p.tap("choose the project "+project, "#menu", project),
				p.sees(project+" among the projects of "+name, fmt.Sprintf(`!!find("#sheet", %q)`, named(language, en("projectGroupRemoveMember"), project))),
			)
		}
		return steps
	}
	usedIn := say(language, "projectGroupUsedMany", "sdk", groupSdk, "version", groupVersion, "n", "2")
	// The group that holds nothing is made first, to be the first of the three.
	empty := append(makeGroup(emptyGroup),
		p.tap("close the group", "#sheet", en("close")),
		p.sees("the sheet to close", closed),
	)
	first := append(makeGroup(firstGroup, firstProject, secondProject),
		p.tap("set the version of the group", "#sheet", en("projectGroupSetVersion")),
		p.sees("the choice of the plugin", `!!document.getElementById("groupPlugin")`),
		p.choose("choose the plugin", "#groupPlugin", groupSdk),
		p.choose("choose the version", "#groupVersion", groupVersion),
		p.tap("use the version in the group", "#sheet", en("projectGroupApply")),
		p.sees("the version among those that the group keeps", fmt.Sprintf(`words(document.getElementById("groupVersions")).includes(%q)`, groupSdk)),
		// The version is used in each project, which takes a task each: the group is deleted once they have ended.
		p.sees("the version to be used in the two projects, which the page says with "+usedIn, `said(`+jsString("^"+regexp.QuoteMeta(usedIn)+"$")+`) !== ""`),
		p.tap("close the group", "#sheet", en("close")),
		p.sees("the sheet to close", closed),
	)
	second := append(makeGroup(secondGroup, thirdProject),
		p.tap("close the group", "#sheet", en("close")),
		p.sees("the sheet to close", closed),
	)
	if err := p.run(slices.Concat(empty, first, second)...); err != nil {
		return err
	}
	if err := p.emptyGroupFirst(); err != nil {
		return err
	}
	// What the application keeps of the groups before one is deleted: the two, in this order, whole.
	all, before, err := p.groups()
	if err != nil {
		return err
	}
	if len(all) != 2 || all[0].Name != firstGroup || all[1].Name != secondGroup ||
		!slices.Equal(all[0].names(), []string{firstProject, secondProject}) || all[0].Versions[groupSdk] != groupVersion ||
		!slices.Equal(all[1].names(), []string{thirdProject}) {
		return fmt.Errorf("the application keeps %s of the two groups that were made, want %s with %s and %s, in this order, with %s %s, and %s with %s",
			before, firstGroup, firstProject, secondProject, groupSdk, groupVersion, secondGroup, thirdProject)
	}
	rows := []string{groupRow(firstGroup, 2, groupVersion), groupRow(secondGroup, 1, "")}
	if err := p.run(
		p.sees("the list of the groups", groupRows+` === `+jsString(asJSON(rows)), groupRows),
		p.tap("open the first group", "#groupList", rows[0]),
		p.sees("the projects of the first group", memberNames()+` === `+jsString(asJSON([]string{firstProject, secondProject})), memberNames()),
		p.tap("delete the group", "#sheet", en("projectGroupDelete")),
		p.sees("the group to be gone from the list, the other one left", groupRows+` === `+jsString(asJSON([]string{rows[1]})), groupRows),
		p.sees("the sheet to close", closed),
	); err != nil {
		return err
	}
	remaining, _, err := p.groups()
	if err != nil {
		return err
	}
	if len(remaining) != 1 || remaining[0].Name != secondGroup {
		return fmt.Errorf("after the group %s was deleted the application keeps %d groups, want only %s", firstGroup, len(remaining), secondGroup)
	}
	deleted := `^` + regexp.QuoteMeta(en("projectGroupDeleted", "name", firstGroup)) + `$`
	if err := p.run(
		p.tapSnack("put the group back", deleted, en("actionUndo")),
		// The first group is before the second again, with what it had: the list says so, and so does what the application keeps.
		p.sees("the group to be back in the list, before the other one", groupRows+` === `+jsString(asJSON(rows)), groupRows),
	); err != nil {
		return err
	}
	if err := p.groupsBecome("the groups that it kept before the first was deleted: its projects in their order, its version, and its place before the other one", before); err != nil {
		return err
	}
	if err := p.run(
		p.tap("open the group that was put back", "#groupList", rows[0]),
		p.sees("the projects of the group that was put back, in their order", memberNames()+` === `+jsString(asJSON([]string{firstProject, secondProject})), memberNames()),
		p.holds("the version of the group to be the one that it kept", fmt.Sprintf(`/%s\s*%s/.test(words(document.getElementById("groupVersions")))`, groupSdk, regexp.QuoteMeta(groupVersion)), `words(document.getElementById("sheet"))`),
		p.tap("close the group", "#sheet", en("close")),
		p.sees("the sheet to close", closed),
	); err != nil {
		return err
	}
	appsession.Report("the group %s, deleted and put back, is as it was: %s", firstGroup, before)
	return w.quiet("the groups", mark)
}

// emptyGroupFirst deletes the group that holds nothing, which is the first of the three that the flow made, and puts it back with
// the button that the page offers. It has no project and no version, so that the request that puts it back says no more than its
// name and its place, 0, and that has to be enough for the application to put it back first: a place of 0 used to be taken for no
// place, and it came back last. It is then deleted for good, which leaves the two groups that the rest of the flow, and the flows
// and the census after it, go on with.
func (p *pages) emptyGroupFirst() error {
	const language = "en"
	en := func(key string, holes ...string) string { return say(language, key, holes...) }
	closed := `!document.getElementById("sheet").classList.contains("open")`
	rows := []string{groupRow(emptyGroup, 0, ""), groupRow(firstGroup, 2, groupVersion), groupRow(secondGroup, 1, "")}
	all, before, err := p.groups()
	if err != nil {
		return err
	}
	if len(all) != 3 || all[0].Name != emptyGroup || len(all[0].Projects) != 0 || len(all[0].Versions) != 0 ||
		all[1].Name != firstGroup || all[2].Name != secondGroup {
		return fmt.Errorf("the application keeps %s of the three groups that were made, want %s with no project and no version, %s and %s, in this order",
			before, emptyGroup, firstGroup, secondGroup)
	}
	deleted := `^` + regexp.QuoteMeta(en("projectGroupDeleted", "name", emptyGroup)) + `$`
	if err := p.run(
		p.sees("the list of the three groups", groupRows+` === `+jsString(asJSON(rows)), groupRows),
		p.tap("open the group "+emptyGroup+", which holds nothing", "#groupList", rows[0]),
		p.tap("delete the group "+emptyGroup, "#sheet", en("projectGroupDelete")),
		p.sees("the group "+emptyGroup+" to be gone from the list, the other two left", groupRows+` === `+jsString(asJSON(rows[1:])), groupRows),
		p.sees("the sheet to close", closed),
		p.tapSnack("put the group "+emptyGroup+" back", deleted, en("actionUndo")),
		// First again, before the other two: the list says so, and so does what the application keeps.
		p.sees("the group "+emptyGroup+" to be back in the list, before the other two", groupRows+` === `+jsString(asJSON(rows)), groupRows),
	); err != nil {
		return err
	}
	if err := p.groupsBecome("the three groups that it kept before the group that holds nothing was deleted: it is the first, with no project and no version", before); err != nil {
		return err
	}
	appsession.Report("the group %s, which held nothing and was the first of three, is the first again once it is put back", emptyGroup)
	// Deleted for good (the Undo that the page offers again is let go), which leaves the two groups that the flow goes on with.
	return p.run(
		p.tap("open the group "+emptyGroup+" again", "#groupList", rows[0]),
		p.tap("delete the group "+emptyGroup+" for good", "#sheet", en("projectGroupDelete")),
		p.sees("the two groups to be left", groupRows+` === `+jsString(asJSON(rows[1:])), groupRows),
		p.sees("the sheet to close", closed),
	)
}

// ---- the backup

// exportName is the name that the file of an export has.
const exportName = "vfox-plus-settings.json"

// exported is the file of an export, as far as the flow reads it: the groups that it holds.
type exported struct {
	App      string `json:"app"`
	Kind     string `json:"kind"`
	Settings struct {
		Groups []struct {
			Name     string            `json:"name"`
			Projects []string          `json:"projects"`
			Versions map[string]string `json:"versions"`
		} `json:"groups"`
	} `json:"settings"`
}

// groupLine tells how the preview of an import says a change of a group, which is backupSet with the name that the settings give
// the groups ("Groups") before the name of the group: what the line begins with ("Groups services: "), and what it has between
// what the group was and what it becomes (" → ").
func groupLine(language, group string) (lead, arrow string) {
	lead, rest, _ := strings.Cut(say(language, "backupSet", "what", say(language, "projectGroups")+" "+group), "{was}")
	arrow, _, _ = strings.Cut(rest, "{now}")
	return lead, arrow
}

// previewsTheGroup reads what the sheet of the import lists and holds it to the one change that the flow made: a line for the
// group firstGroup that says what the group is now, without the project that the flow took out of it, and what it becomes, with
// it. It gives the line.
func (p *pages) previewsTheGroup(language string) (string, error) { //nolint:unparam // As the flows, which take the language of the page.
	changes, err := evaluate[[]string](p, ofPage(`[...document.querySelectorAll("#backupDifferences .item")].map(words)`))
	if err != nil {
		return "", err
	}
	// One difference, to the group: the file has the project and the settings now lack it. The page says what the group is and
	// what it becomes, the version and the folders of its projects each time.
	if len(changes) != 1 {
		return "", fmt.Errorf("the preview of the import lists %d changes, want the one of the group %s: %q", len(changes), firstGroup, changes)
	}
	lead, arrow := groupLine(language, firstGroup)
	was, now, ok := strings.Cut(strings.TrimPrefix(changes[0], lead), arrow)
	if !strings.HasPrefix(changes[0], lead) || !ok || strings.Contains(was, secondProject) || !strings.Contains(now, secondProject) ||
		!strings.Contains(was, firstProject) || !strings.Contains(now, firstProject) || !strings.Contains(was, groupSdk+"@"+groupVersion) {
		return "", fmt.Errorf("the preview of the import says %q of the group %s, want %q and then what it is now, without %s, and %q and what it becomes, with it",
			changes[0], firstGroup, lead, secondProject, arrow)
	}
	return changes[0], nil
}

// backup exports the settings to a file, takes a project out of a group, and imports the file: the sheet shows the one
// difference that it makes, to that group, before it is applied; applying it puts the group back as it was, and the button of the
// snack bar takes the import back.
func (w *webCheck) backup(tab context.Context) (err error) {
	const language = "en"
	mark := w.console.mark()
	dir, err := w.steps.TempDir("vfox-plus-web-check-export-")
	if err != nil {
		return err
	}
	// The browser keeps the file of a download in the directory, as a person's does in the folder of their downloads.
	if _, err := chromedp.Call(tab, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorAllow, DownloadPath: dir}); err != nil {
		return fmt.Errorf("letting the browser keep what it downloads: %w", err)
	}
	defer func() {
		_, reset := chromedp.Call(tab, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorDefault})
		err = errors.Join(err, reset)
	}()
	if err := w.load(tab, "settings", language, false); err != nil {
		return err
	}
	p := w.pages(tab)
	en := func(key string) string { return say(language, key) }
	closed := `!document.getElementById("sheet").classList.contains("open")`

	// The groups as the flow before left them, which the file holds and the import puts back.
	whole, wholeText, err := p.groups()
	if err != nil {
		return err
	}
	if len(whole) != 2 || whole[0].Name != firstGroup || !slices.Equal(whole[0].names(), []string{firstProject, secondProject}) {
		return fmt.Errorf("the application keeps %s, where this flow takes the group %s with %s and %s that the flow of the groups made", wholeText, firstGroup, firstProject, secondProject)
	}
	if err := p.run(
		p.sees("the backup in the settings", `!!document.getElementById("backupCard")`),
		p.tap("export the settings", "#backupCard", en("backupExportAction")),
	); err != nil {
		return err
	}
	file := filepath.Join(dir, exportName)
	content, err := waitForFile(file, pageWait)
	if err != nil {
		return err
	}
	var written exported
	if err := json.Unmarshal([]byte(content), &written); err != nil {
		return fmt.Errorf("the file of the export is not JSON (%w): %.200s", err, content)
	}
	if len(written.Settings.Groups) != 2 || written.Settings.Groups[0].Name != firstGroup || len(written.Settings.Groups[0].Projects) != 2 ||
		written.Settings.Groups[0].Versions[groupSdk] != groupVersion {
		return fmt.Errorf("the file of the export holds %+v, want the groups %s (with two projects and %s %s) and %s", written.Settings.Groups, firstGroup, groupSdk, groupVersion, secondGroup)
	}

	// Takes the last project of the first group out of it, as a person does on the sheet of the group.
	rows := func(projects int) string { return groupRow(firstGroup, projects, groupVersion) }
	left := say(language, "projectGroupLeft", "project", secondProject, "group", firstGroup)
	if err := p.run(
		p.script(`location.hash = "#/projects"`),
		p.sees("the list of the groups", fmt.Sprintf(`!!find("#groupList", %q)`, rows(2)), groupRows),
		p.tap("open the group "+firstGroup, "#groupList", rows(2)),
		p.tap("take "+secondProject+" out of the group", "#sheet", named(language, en("projectGroupRemoveMember"), secondProject)),
		p.sees("the page to say that "+secondProject+" left", `said(`+jsString("^"+regexp.QuoteMeta(left)+"$")+`) !== ""`),
		p.tap("close the group", "#sheet", en("close")),
		p.sees("the sheet to close", closed),
	); err != nil {
		return err
	}
	_, changedText, err := p.groups()
	if err != nil {
		return err
	}
	if changedText == wholeText {
		return fmt.Errorf("taking %s out of the group %s changed nothing that the application keeps: %s", secondProject, firstGroup, changedText)
	}

	// The file is chosen as a person chooses it, and the sheet says what applying it would change before it does.
	if err := p.run(
		p.script(`location.hash = "#/settings"`),
		p.sees("the backup in the settings", `!!document.getElementById("backupFile")`),
		func() error {
			if err := chromedp.Do(tab, chromedp.SetUploadFiles("#backupFile", []string{file})); err != nil {
				return fmt.Errorf("choosing the file of the export: %w", err)
			}
			return nil
		},
		p.sees("the sheet that previews the import, with what it changes", fmt.Sprintf(`document.getElementById("sheetTitle").textContent === %q && !!document.querySelector("#backupDifferences .item")`, en("backupPreviewTitle"))),
	); err != nil {
		return err
	}
	said, err := p.previewsTheGroup(language)
	if err != nil {
		return err
	}
	appsession.Report("the preview of the import says: %s", said)
	// Nothing is changed until the import is applied.
	if _, text, err := p.groups(); err != nil || text != changedText {
		return fmt.Errorf("the application keeps %s while the import is only previewed (%v), want what it kept before: %s", text, err, changedText) //nolint:errorlint // err is nil where only the text differs
	}
	applied := `^` + regexp.QuoteMeta(en("backupApplied")) + `$`
	if err := p.run(
		p.tap("apply the import", "#sheet", en("backupApply")),
		p.sees("the import to be applied, which the page says with "+en("backupApplied"), `said(`+jsString(applied)+`) !== ""`),
		p.sees("the sheet to close", closed),
	); err != nil {
		return err
	}
	if err := p.groupsBecome("the groups of the file, as they were when it was exported", wholeText); err != nil {
		return err
	}
	if err := p.run(
		p.tapSnack("take the import back", applied, en("actionUndo")),
	); err != nil {
		return err
	}
	if err := p.groupsBecome("the groups as they were before the import", changedText); err != nil {
		return err
	}
	// The project is put back by the sheet of the group, which is how the flows after leave the groups as the first one made them.
	back := say(language, "projectGroupAddProject")
	if err := p.run(
		p.script(`location.hash = "#/projects"`),
		p.sees("the list of the groups", fmt.Sprintf(`!!find("#groupList", %q)`, rows(1)), groupRows),
		p.tap("open the group "+firstGroup, "#groupList", rows(1)),
		p.tap("add a project to the group", "#sheet", back),
		p.tap("choose the project "+secondProject, "#menu", secondProject),
		p.sees(secondProject+" among the projects of the group", fmt.Sprintf(`!!find("#sheet", %q)`, named(language, en("projectGroupRemoveMember"), secondProject))),
		p.tap("close the group", "#sheet", en("close")),
		p.sees("the sheet to close", closed),
	); err != nil {
		return err
	}
	if err := p.groupsBecome("the groups as they were exported", wholeText); err != nil {
		return err
	}
	return w.quiet("the backup", mark)
}
