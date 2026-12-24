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
	"fmt"
	"slices"
	"testing"

	"github.com/chromedp/chromedp"
)

// The fold that shows how far a task has come (.taskfold of tasks.css, which tasks.ts makes under the row of a task in the list and dock.ts
// in the dock) folds in as the task runs and away a moment after it ended, on the spring that folds the lists: its row of the grid goes from
// nothing to what the fold holds, and back, in the frames that the browser draws between, and takes its place at once where the browser asks
// for less motion. The style sheet is that of the web interface (the springs are the tokens of theme.css, the fold is tasks.css), and the
// elements are those that the two scripts make: a fold, the box that it clips to, and the line that holds the stages and the wave of the
// task; that they make them, and when they open the fold, is held by their own tests (dock.test.ts, tasks.test.ts, tasks-style.test.ts).
func TestTheFoldOfATaskOpensAndClosesOnTheSpringOfTheListsAndAtOnceWhereTheBrowserAsksForLess(t *testing.T) {
	const foldMarkup = `<div id="%s" class="taskfold"><div><div class="taskrun"><vfox-task-stages></vfox-task-stages><vfox-task-wave></vfox-task-wave></div></div></div>`
	tab, base := serve(t, page(`<!doctype html><title>folds</title><link rel="icon" href="data:,"><style>`+webSource(t, "theme.css")+webSource(t, "tasks.css")+`</style>
<div id="list">`+fmt.Sprintf(foldMarkup, "listFold")+`</div>
<div id="dock" class="dock"><span class="docklead">an installation</span>`+fmt.Sprintf(foldMarkup, "dockFold")+`</div>`))
	if err := chromedp.Do(tab, chromedp.Navigate(base+"/")); err != nil {
		t.Fatal(err)
	}
	open := func(id string) string { return `document.getElementById("` + id + `").classList.add("open")` }
	shut := func(id string) string { return `document.getElementById("` + id + `").classList.remove("open")` }

	// The folds, and what is watched with each: in the dock the card around the fold grows as it opens, which the person sees of it.
	folds := []struct {
		what    string
		id      string
		selects string   // the fold
		watched []string // what the recorder watches: the fold, and what grows with it
		around  string   // what grows with the fold, if anything does
	}{
		{"the fold of a task in the list", "listFold", "#listFold", []string{"#listFold"}, ""},
		{"the fold of the task in the dock", "dockFold", "#dockFold", []string{"#dockFold", "#dock"}, "#dock"},
	}
	// eases holds a number of a part of the page to the way of a spring in a recording of the fold: from where it stood to where it came to
	// rest, in the frames that saw it on its way, and not back, growing where the fold opened and shrinking where it closed.
	eases := func(who string, recording Recording, selector string, grows bool) {
		t.Helper()
		series := recording.Of(selector, Height)
		show(t, who+", its height", series, 0.5)
		way := series.Way(0.5)
		if err := way.Eased(20, 3, 2); err != nil {
			t.Errorf("%s: %v (height: %.1f)", who, err, series)
		}
		if grows && way.From >= way.To || !grows && way.From <= way.To {
			t.Errorf("%s went from %.1f to %.1f, want it to %s", who, way.From, way.To, map[bool]string{true: "grow", false: "shrink"}[grows])
		}
	}
	for _, f := range folds {
		opened := watch(t, tab, open(f.id), f.watched...)
		eases(f.what+" opens", opened, f.selects, true)
		if way := opened.Of(f.selects, Height).Way(0.5); way.From > 1 {
			t.Errorf("%s was %.1f high before it opened, want it folded away", f.what, way.From)
		}
		if ran := opened.Ran(f.selects); !slices.Contains(ran, "grid-template-rows") {
			t.Errorf("%s opened by %v, want its row of the grid on the spring", f.what, ran)
		}
		if f.around != "" {
			eases(f.what+" opens, what it opens in", opened, f.around, true)
		}

		closed := watch(t, tab, shut(f.id), f.watched...)
		eases(f.what+" closes", closed, f.selects, false)
		if way := closed.Of(f.selects, Height).Way(0.5); way.To > 1 {
			t.Errorf("%s is %.1f high after it closed, want it folded away", f.what, way.To)
		}
		if ran := closed.Ran(f.selects); !slices.Contains(ran, "grid-template-rows") {
			t.Errorf("%s closed by %v, want its row of the grid on the spring", f.what, ran)
		}
		if f.around != "" {
			eases(f.what+" closes, what it closes in", closed, f.around, false)
		}
	}

	// Where the browser asks for less motion the fold is in its place at once, open and closed: no frame sees it, or what it opens in, on its way.
	if err := Emulate(tab, "light", true); err != nil {
		t.Fatal(err)
	}
	for _, f := range folds {
		for _, step := range []struct{ how, statements string }{{"opens", open(f.id)}, {"closes", shut(f.id)}} {
			recording := watch(t, tab, step.statements, f.watched...)
			for _, selector := range f.watched {
				series := recording.Of(selector, Height)
				show(t, fmt.Sprintf("%s %s where the browser asks for less motion, the height of %s", f.what, step.how, selector), series, 0.5)
				if err := series.Way(0.5).Jumped(); err != nil {
					t.Errorf("%s %s where the browser asks for less motion: %s: %v (height: %.1f)", f.what, step.how, selector, err, series)
				}
			}
		}
	}
}
