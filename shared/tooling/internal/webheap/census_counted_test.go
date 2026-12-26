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

package webheap

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/chrome"
)

// counted is a count that rolls as the page draws it (countedText of mygo/web/src/count-text.ts): its words whole in a text that is
// transparent and is read aloud, and again in the pieces that the eye follows, which are hidden from assistive technology, with the
// number in a counter that holds it whole in a text that no eye sees and, hidden as well, its digits.
func counted(before, number, after string) string {
	return `<span class="countspoken">` + before + number + after + `</span>` +
		`<span aria-hidden="true">` + before + `<span class="countnum"><span class="spoken">` + number + `</span>` +
		`<span aria-hidden="true">` + number + `</span></span>` + after + `</span>`
}

// censusOfPage takes the census of a page in a browser of the test's own, which is as wide as a phone.
func censusOfPage(t *testing.T, page string) (Census, string) {
	t.Helper()
	binary := needChrome(t)
	ownTemporaryDirectory(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	// The tests open pages of their own, on computers (CI, containers) that may not let Chrome have its sandbox.
	allocator, stopAllocator := chromedp.NewExecAllocator(ctx, chrome.Options(binary, 412, 915, chrome.WithoutSandbox())...)
	t.Cleanup(stopAllocator)
	tab, closeTab := chromedp.NewContext(allocator)
	t.Cleanup(closeTab)
	if err := chromedp.Do(tab, chromedp.Navigate("data:text/html;charset=utf-8,"+url.PathEscape(page))); err != nil {
		t.Fatal(err)
	}
	census, written, err := TakeCensus(tab)
	if err != nil {
		t.Fatalf("%v\n%s", err, written)
	}
	return census, written
}

// The lines of the census that name what it found, a row that has two buttons with words on them and a control under 24 px, say what
// a person reads there: a count that rolls once, and not as the text of the element has it, with its words twice.
func TestTheCensusNamesWhatItFindsByWhatAPersonReadsOfIt(t *testing.T) {
	page := `<!doctype html><meta charset="utf-8"><title>census</title>
<style>
  .list > div { display: flex; gap: 8px; width: 360px }
  button { height: 40px; padding: 0 12px }
  .countspoken { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; opacity: 0 }
  .countnum > .spoken { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; opacity: 0 }
  .tiny { width: 20px; height: 20px; padding: 0; overflow: hidden }
</style>
<div class="list">
  <div class="item"> <b>services</b> <button type="button">Open</button> <button type="button">` + counted("Plan (", "2", ")") + `</button> </div>
</div>
<button type="button" class="tiny">` + counted("", "9", "+") + `</button>
<button type="button" class="tiny" aria-label="Close"><span aria-hidden="true">x</span></button>`
	census, written := censusOfPage(t, page)

	if census.RowsWithTwoActions != 1 || len(census.TwoActionRows) != 1 || census.TwoActionRows[0] != "div.item: services Open Plan (2)" {
		t.Errorf("the row with two buttons is %d, %q, want div.item with what a person reads in it: services Open Plan (2)\n%s", census.RowsWithTwoActions, census.TwoActionRows, written)
	}
	// The control that is under 24 px by its words is named by them, once, and the one that has a label is named by its label.
	if census.Targets.Under24 != 2 || len(census.Targets.Small) != 2 {
		t.Fatalf("the controls under 24 px are %d, %q, want the two of 20 px\n%s", census.Targets.Under24, census.Targets.Small, written)
	}
	for at, want := range []string{`button.tiny "9+" 20x20`, `button.tiny "Close" 20x20`} {
		if census.Targets.Small[at] != want {
			t.Errorf("the control under 24 px at %d is %q, want %q\n%s", at, census.Targets.Small[at], want, written)
		}
	}
}
