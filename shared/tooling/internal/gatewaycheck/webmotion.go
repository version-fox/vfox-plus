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
	"math"
	"slices"
	"strings"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
)

// The motion of the web interface, as the browser draws it, which `web-check` records in Chrome
// (docs/en/dev/design-system.md#motion): a picture says where a part ended, and a part that came in on a spring is in its place
// in it, as one that appeared at once is. The flows here ask the browser for every frame that follows a click where the parts that
// move are (chrome.Record), and what each says is how a number went from the frame in which the part came to the frame in which it
// rested:
//
//   - the sheet of the plan: the step that the preview is comes in from the end and fades in, and the field that it goes back to
//     comes in from the start, on the springs of a page that opens over another;
//   - the groups of projects: the section that holds them grows in as the first group is made and folds away as the last is deleted,
//     the sheet of the group goes from asking its name to the group as a step does, and a project of the group grows in as it is
//     added and folds away as it is taken out, with the line that says that the group has none the other way round;
//   - and the same steps where the browser asks for less motion (the setting of the system, which the browser is made to have),
//     where no frame sees a part on its way, and the part is in its place at once.
//
// A spring is a number that was seen in several frames between its places, that did not go back on its way, and that went past its
// end by no more than a spring that overshoots does; the page is at rest, then, when it runs no more animations than it did before
// the click. What moves is what the style sheet says (.sheetstep, .nrow of mygo/web/src/theme.css); that the scripts of the page
// make these elements where a step comes and a row goes is held by their own tests (sheet-step.test.ts, groups-fold.test.ts).

const (
	// beforeTheClick is how long the page is watched before a step acts: the frames in which the parts stand where they stood.
	beforeTheClick = 150 * time.Millisecond
	// theSprings is how long the page is watched after it shows what the step leads to: the slowest spring of the page, which is that
	// of space (slow), settles in 654 ms.
	theSprings = 900 * time.Millisecond
)

// What the flows watch: the step of the sheet that is shown, the section of the groups on the page of the projects and the row of
// a group in its list, the projects of the sheet of a group and the line that says that it has none. A row of a list that folds is a
// wrapper (.nrow) around what it holds (.nclip), and it is the wrapper that grows and folds.
const (
	sheetStep    = "#sheetBody .sheetstep"
	groupsFold   = ".nrow:has(> .nclip > #groupsCard)"
	memberFold   = "#groupMembers .nrow"
	noMemberFold = "#sheet .nrow:has(> .nclip > p.muted)"
)

// groupFold is the wrapper of the row of the group in the list of the groups, found by the name that the row says.
func groupFold(name string) string {
	return fmt.Sprintf(`#groupList .nrow:has(.rowopen[aria-label^="%s, "])`, name)
}

// A spring is how a number of an element is to go over the frames that follow a click.
type spring struct {
	what      string // what moves, and how, for the one who reads a failure.
	selector  string
	measure   func(chrome.Box) float64
	tolerance float64 // how little is no change.
	direction float64 // 1 where the number grows on its way, -1 where it shrinks.
	far       float64 // at least how far from its end it begins.
	between   int     // in how many frames, at least, it is seen on its way.
	past      float64 // by how much, at most, it goes past its end.
}

// slides is a part that comes in from a side by the 40 px of a step (vtFromEnd, vtFromStart): its left goes from where it is to
// where it rests, down where it comes from the end and up where it comes from the start.
func slides(what, selector string, direction float64) spring { //nolint:unparam // As fades and folds, which take the element that they look at.
	return spring{what: what, selector: selector, measure: chrome.Left, tolerance: 0.5, direction: direction, far: 20, between: 3, past: 4}
}

// fades is a part whose opacity goes from nothing to what it is, or the way back.
func fades(what, selector string, direction float64) spring {
	return spring{what: what, selector: selector, measure: chrome.Opacity, tolerance: 0.02, direction: direction, far: 0.5, between: 2, past: 0.05}
}

// folds is a row whose wrapper grows from nothing to its height, or folds it away, by at least far. The track of the grid takes no
// more than the row has, so that a spring does not take it past its height.
func folds(what, selector string, direction, far float64) spring {
	return spring{what: what, selector: selector, measure: chrome.Height, tolerance: 0.5, direction: direction, far: far, between: 3, past: 2}
}

// seen says why the recording does not show the number on a spring, or how it went where it does.
func (s spring) seen(recording chrome.Recording) (string, error) {
	series := recording.Of(s.selector, s.measure)
	way := series.Way(s.tolerance)
	if err := way.Eased(s.far, s.between, s.past); err != nil {
		return "", fmt.Errorf("%s: %w (in %d frames it went %.1f)", s.what, err, len(series), series.Trace(s.tolerance))
	}
	if (way.To-way.From)*s.direction <= 0 {
		return "", fmt.Errorf("%s: it went from %.1f to %.1f, the other way (in %d frames it went %.1f)", s.what, way.From, way.To, len(series), series.Trace(s.tolerance))
	}
	return fmt.Sprintf("%s: %.1f to %.1f, seen on its way in %d of %d frames: %.1f", s.what, way.From, way.To, way.Between, way.Frames, series.Trace(s.tolerance)), nil
}

// still says why the recording does not show the number in its place at once, or how it went where it does: no frame saw it on its
// way, as no frame does where the browser asks for less motion.
func (s spring) still(recording chrome.Recording) (string, error) {
	series := recording.Of(s.selector, s.measure)
	way := series.Way(s.tolerance)
	if err := way.Jumped(); err != nil {
		return "", fmt.Errorf("%s, where the browser asks for less motion: %w (in %d frames it went %.1f)", s.what, err, len(series), series.Trace(s.tolerance))
	}
	return fmt.Sprintf("%s, where the browser asks for less motion: %.1f to %.1f, seen on its way in %d of %d frames", s.what, way.From, way.To, way.Between, way.Frames), nil
}

// inPlace says why the recording does not show the number in its place at once, the way that the page makes a part come for a person
// who asks for less motion (the part has no animation to play, so that no frame sees it where it comes from either), or how it went
// where it does.
func (s spring) inPlace(recording chrome.Recording) (string, error) {
	said, err := s.still(recording)
	if err != nil {
		return "", err
	}
	series := recording.Of(s.selector, s.measure)
	if way := series.Way(s.tolerance); math.Abs(way.To-way.From) > s.tolerance {
		return "", fmt.Errorf("%s, where the browser asks for less motion: it was %.1f in its first frame, and %.1f where it came to rest, which is a frame that shows it where it came from (in %d frames it went %.1f)",
			s.what, way.From, way.To, len(series), series.Trace(s.tolerance))
	}
	return said, nil
}

// expect checks what the recording drew against the springs, and says how each went in the report of the run.
func expect(recording chrome.Recording, springs ...spring) error {
	if err := recording.Idle(); err != nil {
		return err
	}
	for _, one := range springs {
		said, err := one.seen(recording)
		if err != nil {
			return err
		}
		appsession.Report("%s", said)
	}
	return nil
}

// expectStill is expect where the browser asks for less motion: no frame sees a part on its way.
func expectStill(recording chrome.Recording, springs ...spring) error {
	return expectEach(recording, spring.still, springs)
}

// expectInPlace is expectStill where the page has no animation to play for the person who asks for less motion, so that the parts are
// in their places in the first frame that sees them: the plan and the groups of the web interface.
func expectInPlace(recording chrome.Recording, springs ...spring) error {
	return expectEach(recording, spring.inPlace, springs)
}

func expectEach(recording chrome.Recording, check func(spring, chrome.Recording) (string, error), springs []spring) error {
	if err := recording.Idle(); err != nil {
		return err
	}
	for _, one := range springs {
		said, err := check(one, recording)
		if err != nil {
			return err
		}
		appsession.Report("%s", said)
	}
	return nil
}

// ranOn fails unless the animations that the style sheet runs on the element include each of the names: the part moved on the
// spring that the style sheet gives it, and not on another.
func ranOn(what string, recording chrome.Recording, selector string, names ...string) error {
	ran := recording.Ran(selector)
	for _, name := range names {
		if !slices.Contains(ran, name) {
			return fmt.Errorf("%s: the animations that ran on %s are %s, which lack %s", what, selector, strings.Join(ran, ", "), name)
		}
	}
	return nil
}

// atRest is the expression that is true when no animation runs on the page: a sheet that opened, or a row that folded, is in its
// place, and what the next step moves is seen from there.
const atRest = `document.getAnimations().every((one) => one.playState !== "running")`

// watching has the recorder watch the selectors while the step acts, and until the page shows what the step leads to and the
// springs have come to rest: what the page drew meanwhile. The page is at rest when the watching begins, so that what is seen
// moving is what the step moved: a sheet that was still coming in would take the part that comes in with it.
func (p *pages) watching(what, arrived string, selectors []string, act step) (chrome.Recording, error) {
	if err := p.poll("the page to be at rest, before "+what, atRest); err != nil {
		return nil, err
	}
	recorder, err := chrome.Record(p.tab, selectors...)
	if err != nil {
		return nil, err
	}
	time.Sleep(beforeTheClick)
	if err := act(); err != nil {
		_, _ = recorder.Stop()
		return nil, err
	}
	if err := p.poll(what, arrived); err != nil {
		_, _ = recorder.Stop()
		return nil, err
	}
	time.Sleep(theSprings)
	return recorder.Stop()
}

// motion records what the page draws as the plan goes from the field that asks to the preview and back, and as a group of projects
// is made, filled, emptied and deleted, on the springs of the page and where the browser asks for less motion. It comes where the
// application keeps no group, which is where the section that holds them is seen to come and to go, and leaves none.
func (w *webCheck) motion(tab context.Context) (err error) {
	const language = "en"
	mark := w.console.mark()
	// The browser and the application are left as they were found, whatever the flow did to them: a group that a failed step left
	// would fail the flows that come after this one, which look for no other.
	defer func() {
		if reset := chrome.Emulate(tab, "light", false); reset != nil && err == nil {
			err = reset
		}
		w.pages(tab).deleteGroups(motionGroup, nextGroup, stillGroup)
	}()
	if err := w.planMotion(tab, language); err != nil {
		return fmt.Errorf("the plan: %w", err)
	}
	if err := w.groupMotion(tab, language); err != nil {
		return fmt.Errorf("the groups: %w", err)
	}
	return w.quiet("the motion of the page", mark)
}

// deleteGroups deletes those of the groups that the application keeps, as the page asks it to (the answer of a group that is not
// there is a failed request, which the console of the browser would count), and says nothing of a page that cannot.
func (p *pages) deleteGroups(names ...string) {
	kept, _, err := p.groups()
	if err != nil {
		return
	}
	for _, one := range kept {
		if slices.Contains(names, one.Name) {
			_, _ = chromedp.Run(p.tab, chromedp.Evaluate[chromedp.Void](fmt.Sprintf(
				`fetch("/api/groups?name=" + encodeURIComponent(%q), {method: "DELETE", credentials: "same-origin", headers: {"Content-Type": "application/json"}}).then(() => undefined)`, one.Name),
				chromedp.EvalAwaitPromise))
		}
	}
}

// planMotion goes from the field of the plan to its preview and back, and does so again where the browser asks for less motion.
// Nothing is applied: the plan is previewed, which the application answers without doing anything.
func (w *webCheck) planMotion(tab context.Context, language string) error {
	if err := w.load(tab, "registry", language, false); err != nil {
		return err
	}
	p := w.pages(tab)
	field, preview := `!!document.getElementById("planText")`, `!!document.getElementById("planBody")`
	if err := p.run(
		p.sees("the plugins of the registry", `!!document.querySelector("#pluginList .pcard")`),
		p.press("#planBtn"),
		p.sees("the field of the plan", field),
		p.fill("#planText", "nodejs@"+planned),
	); err != nil {
		return err
	}
	toPreview := func() (chrome.Recording, error) {
		return p.watching("the preview of the plan", preview, []string{sheetStep}, p.tap("preview the plan", "#sheet", say(language, "planPreview")))
	}
	toField := func() (chrome.Recording, error) {
		return p.watching("the field of the plan", field, []string{sheetStep}, p.press("#planBack"))
	}
	forward := func() []spring {
		return []spring{slides("the preview comes in from the end (its left)", sheetStep, -1), fades("the preview fades in (its opacity)", sheetStep, 1)}
	}
	back := func() []spring {
		return []spring{slides("the field comes back in from the start (its left)", sheetStep, 1), fades("the field fades in (its opacity)", sheetStep, 1)}
	}

	recording, err := toPreview()
	if err != nil {
		return err
	}
	if err := expect(recording, forward()...); err != nil {
		return fmt.Errorf("the step to the preview: %w", err)
	}
	if err := ranOn("the step to the preview", recording, sheetStep, "vtFromEnd", "fadeIn"); err != nil {
		return err
	}
	if recording, err = toField(); err != nil {
		return err
	}
	if err := expect(recording, back()...); err != nil {
		return fmt.Errorf("the step back to the field: %w", err)
	}
	if err := ranOn("the step back to the field", recording, sheetStep, "vtFromStart", "fadeIn"); err != nil {
		return err
	}

	// Where the browser asks for less motion the steps are in their places at once.
	if err := chrome.Emulate(tab, "light", true); err != nil {
		return err
	}
	if recording, err = toPreview(); err != nil {
		return err
	}
	if err := expectInPlace(recording, forward()...); err != nil {
		return fmt.Errorf("the step to the preview: %w", err)
	}
	if recording, err = toField(); err != nil {
		return err
	}
	if err := expectInPlace(recording, back()...); err != nil {
		return fmt.Errorf("the step back to the field: %w", err)
	}
	if err := chrome.Emulate(tab, "light", false); err != nil {
		return err
	}
	return p.run(
		p.tap("close the sheet of the plan", "#sheet", say(language, "cancel")),
		p.sees("the sheet to close", `!document.getElementById("sheet").classList.contains("open")`),
	)
}

// Where the flow of the groups makes its groups: groups of its own, so that the groups that the other flows make are not these.
const (
	motionGroup = "motion"
	nextGroup   = "motion2"
	stillGroup  = "still"
)

// groupMotion makes a group of projects, adds a project to it and takes it out, makes a second group, deletes the first and then the
// second, and does the first and the last again where the browser asks for less motion. What it sees of them: the section that holds
// the groups grows in with the first and folds away with the last, a group of the list grows in and folds away on its own while
// another stays, the sheet of a group goes from its name to the group as a step, and its projects fold as the rows of a list do.
func (w *webCheck) groupMotion(tab context.Context, language string) error {
	if err := w.load(tab, "projects", language, false); err != nil {
		return err
	}
	p := w.pages(tab)
	en := func(key string) string { return say(language, key) }
	closed := `!document.getElementById("sheet").classList.contains("open")`
	if all, text, err := p.groups(); err != nil {
		return err
	} else if len(all) != 0 {
		return fmt.Errorf("the application keeps groups (%s): the motion of the section that holds them is seen as the first one is made and "+
			"the last one is deleted, which is where it has none", text)
	}

	// A group is made: its name is asked for, and the sheet of the group follows as the next step, while the group comes into the list
	// behind it, and the section that holds the list with it where it is the first.
	create := func(name string, selectors ...string) (chrome.Recording, error) {
		if err := p.run(
			p.tap("make a group", "#pages", en("projectGroupNew")),
			p.sees("the field for the name of the group", `!!document.getElementById("groupName")`),
			p.fill("#groupName", name),
		); err != nil {
			return nil, err
		}
		shown := fmt.Sprintf(`document.getElementById("sheetTitle").textContent === %q && !!find("#sheet", %q) && !!document.querySelector(%q)`,
			name, en("projectGroupAddProject"), fmt.Sprintf(`#groupList .rowopen[aria-label^="%s, "]`, name))
		return p.watching("the sheet of the group "+name+", and the group in the list", shown, append([]string{sheetStep}, selectors...),
			p.tap("create the group "+name, "#sheet", en("projectGroupCreate")))
	}
	// The sheet of a group that is in the list is opened, and the group is deleted: the sheet closes, and the group goes from the list.
	remove := func(name, gone string, selectors ...string) (chrome.Recording, error) {
		if err := p.run(
			p.press(fmt.Sprintf(`#groupList .rowopen[aria-label^="%s, "]`, name)),
			p.sees("the sheet of the group "+name, fmt.Sprintf(`document.getElementById("sheetTitle").textContent === %q && !!find("#sheet", %q)`, name, en("projectGroupDelete"))),
		); err != nil {
			return nil, err
		}
		return p.watching("the group "+name+" to be gone", gone, selectors, p.tap("delete the group "+name, "#sheet", en("projectGroupDelete")))
	}
	closeGroup := func() error {
		return p.run(p.tap("close the group", "#sheet", en("close")), p.sees("the sheet to close", closed))
	}
	section := func(what string, direction float64) spring { return folds(what, groupsFold, direction, 40) }
	nameToGroup := slides("the sheet goes from the name to the group, in from the end (its left)", sheetStep, -1)

	// The first group: the section grows in, and the sheet of the group comes as a step.
	recording, err := create(motionGroup, groupsFold)
	if err != nil {
		return err
	}
	if err := expect(recording, section("the section of the groups grows in as the first group is made (its height)", 1),
		fades("the section fades in (its opacity)", groupsFold, 1), nameToGroup); err != nil {
		return fmt.Errorf("the first group that is made: %w", err)
	}
	if err := ranOn("the first group that is made", recording, groupsFold, "rowIn"); err != nil {
		return err
	}
	if err := ranOn("the first group that is made", recording, sheetStep, "vtFromEnd"); err != nil {
		return err
	}

	// A project is added: its row grows in, and the line that said that there is none folds away.
	member := fmt.Sprintf(`!!find("#sheet", %q)`, named(language, en("projectGroupRemoveMember"), firstProject))
	if err := p.run(
		p.tap("add a project to the group", "#sheet", en("projectGroupAddProject")),
		p.sees("the menu of the projects", fmt.Sprintf(`!!find("#menu", %q)`, firstProject)),
	); err != nil {
		return err
	}
	if recording, err = p.watching("the project among those of the group", member, []string{memberFold, noMemberFold},
		p.tap("choose the project "+firstProject, "#menu", firstProject)); err != nil {
		return err
	}
	if err := expect(recording, folds("the row of the project grows in (its height)", memberFold, 1, 30),
		folds("the line that says there is no project folds away (its height)", noMemberFold, -1, 12)); err != nil {
		return fmt.Errorf("the project that is added: %w", err)
	}
	if err := ranOn("the project that is added", recording, memberFold, "rowInList"); err != nil {
		return err
	}

	// And taken out: its row folds away, and the line grows in.
	if recording, err = p.watching("the project to be out of the group", `!document.getElementById("groupMembers")`, []string{memberFold, noMemberFold},
		p.tap("take the project out of the group", "#sheet", named(language, en("projectGroupRemoveMember"), firstProject))); err != nil {
		return err
	}
	if err := expect(recording, folds("the row of the project folds away (its height)", memberFold, -1, 30),
		folds("the line that says there is no project grows in (its height)", noMemberFold, 1, 12)); err != nil {
		return fmt.Errorf("the project that is taken out: %w", err)
	}
	if err := ranOn("the project that is taken out", recording, memberFold, "grid-template-rows"); err != nil {
		return err
	}
	if err := closeGroup(); err != nil {
		return err
	}

	// A second group: its row grows in the list that has the first, and the section stays as it is.
	if recording, err = create(nextGroup, groupFold(nextGroup)); err != nil {
		return err
	}
	if err := expect(recording, folds("the row of the second group grows in (its height)", groupFold(nextGroup), 1, 30), nameToGroup); err != nil {
		return fmt.Errorf("the second group that is made: %w", err)
	}
	if err := ranOn("the second group that is made", recording, groupFold(nextGroup), "rowInList"); err != nil {
		return err
	}
	if err := closeGroup(); err != nil {
		return err
	}

	// The first group is deleted: its row folds away, and the second stays.
	gone := fmt.Sprintf(`!document.querySelector(%q) && !!document.getElementById("groupsCard")`, groupFold(motionGroup))
	if recording, err = remove(motionGroup, gone, groupFold(motionGroup)); err != nil {
		return err
	}
	if err := expect(recording, folds("the row of the first group folds away (its height)", groupFold(motionGroup), -1, 30)); err != nil {
		return fmt.Errorf("the first group that is deleted: %w", err)
	}
	if err := ranOn("the first group that is deleted", recording, groupFold(motionGroup), "grid-template-rows"); err != nil {
		return err
	}

	// The second is the last: the section folds away.
	if recording, err = remove(nextGroup, `!document.getElementById("groupsCard")`, groupsFold); err != nil {
		return err
	}
	if err := expect(recording, section("the section of the groups folds away as the last group is deleted (its height)", -1),
		fades("the section fades out (its opacity)", groupsFold, -1)); err != nil {
		return fmt.Errorf("the last group that is deleted: %w", err)
	}
	if err := ranOn("the last group that is deleted", recording, groupsFold, "grid-template-rows"); err != nil {
		return err
	}
	if err := p.sees("the sheet to close", closed)(); err != nil {
		return err
	}

	// Where the browser asks for less motion the section is there at once, and gone at once.
	if err := chrome.Emulate(tab, "light", true); err != nil {
		return err
	}
	if recording, err = create(stillGroup, groupsFold); err != nil {
		return err
	}
	if err := expectInPlace(recording, section("the section of the groups (its height)", 1), nameToGroup); err != nil {
		return fmt.Errorf("the first group that is made: %w", err)
	}
	if err := closeGroup(); err != nil {
		return err
	}
	if recording, err = remove(stillGroup, `!document.getElementById("groupsCard")`, groupsFold); err != nil {
		return err
	}
	if err := expectInPlace(recording, section("the section of the groups (its height)", -1)); err != nil {
		return fmt.Errorf("the last group that is deleted: %w", err)
	}
	if err := p.sees("the sheet to close", closed)(); err != nil {
		return err
	}
	// What the application keeps is what it kept: no group.
	if all, text, err := p.groups(); err != nil {
		return err
	} else if len(all) != 0 {
		return fmt.Errorf("the application keeps %s of the groups that were deleted, want none", text)
	}
	return nil
}
