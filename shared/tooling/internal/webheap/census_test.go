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
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// overEveryBudget is a census that is over every budget of the design system that the web census measures.
const overEveryBudget = `{
	"dark": true, "width": 360, "words": 400,
	"prose": {"blocks": 4, "words": 40, "longest": ["12: A sentence that goes on and on"]},
	"helpers": 4, "helperLines": ["5: A small line under a title"],
	"contrast": {"measured": 30, "failing": 2, "worst": [{"ratio": 2.95, "text": "Installed", "at": "span.tag"}]},
	"rowsWithTwoActions": 1, "twoActionRows": ["div.item: nodejs Install Use"],
	"wallpaper": ["folder×3"],
	"offScale": {"13": 2}, "offScaleTexts": ["13 px: Not on the scale at span.t-x"],
	"targets": {"total": 20, "under24": 1, "under40": 3, "small": ["button.iconbtn \"Close\" 20x20"]},
	"overflow": true,
	"cut": ["A title that is far too long is 120 px wide where it has 80"],
	"sticking": ["button at 340 to 368 in a row whose inside is 16 to 344"]
}`

func TestOverHoldsAScreenToTheBudgetsOfTheDesignSystem(t *testing.T) {
	var census Census
	if err := json.Unmarshal([]byte(overEveryBudget), &census); err != nil {
		t.Fatal(err)
	}
	over := census.Over(false)
	// Each budget once, with what makes the screen be over it.
	for _, want := range []string{
		`2 texts under the contrast of WCAG AA (4.5:1, 3:1 for large text): 2.95:1 "Installed" at span.tag`,
		"the page is wider than its window",
		`1 controls under 24 px: button.iconbtn "Close" 20x20`,
		"sizes off the type scale, 13 px (2): 13 px: Not on the scale at span.t-x",
		"1 rows of a list with two buttons that have words on them: div.item: nodejs Install Use",
		"lists in which three rows or more start with the same icon: folder×3",
		"4 sentences of eight words or more, where 3 may be: 12: A sentence that goes on and on",
		"4 small lines of four words or more, where 3 may be: 5: A small line under a title",
		"titles and texts of controls that an ellipsis cuts short: A title that is far too long is 120 px wide where it has 80",
		"controls and texts that a row of a list holds beyond its padding: button at 340 to 368 in a row whose inside is 16 to 344",
	} {
		if !contains(over, want) {
			t.Errorf("the census is over %q, which Over does not say:\n%s", want, strings.Join(over, "\n"))
		}
	}
	if len(over) != 10 {
		t.Errorf("Over says %d budgets, want the 10:\n%s", len(over), strings.Join(over, "\n"))
	}
	// A screen in Chinese is held to the budgets of the layout, and not to the two of the copy.
	chinese := census.Over(true)
	if len(chinese) != 8 || strings.Contains(strings.Join(chinese, "\n"), "sentences") || strings.Contains(strings.Join(chinese, "\n"), "small lines") {
		t.Errorf("Over in Chinese says %q, want the 8 budgets of the layout", chinese)
	}
}

func TestOverLetsAScreenThatHoldsBe(t *testing.T) {
	var census Census
	// At the budgets of the copy, which are three of each, and under all the others.
	holding := `{"prose": {"blocks": 3}, "helpers": 3, "contrast": {"measured": 30}, "offScale": {}, "targets": {"total": 20, "under40": 4}}`
	if err := json.Unmarshal([]byte(holding), &census); err != nil {
		t.Fatal(err)
	}
	if over := census.Over(false); len(over) != 0 {
		t.Errorf("a screen at its budgets is over %q", over)
	}
}

func TestTheCensusOfADialogIsTheDialog(t *testing.T) {
	s := newServer(t, modal)
	directory := t.TempDir()
	written := filepath.Join(directory, "census.json")
	if got := runTool(t, s, "-screenshot", filepath.Join(directory, "page.png"), "-audit", written, "-window", "412,915"); got.err != nil {
		t.Fatal(got.err)
	}
	data, err := os.ReadFile(written)
	if err != nil {
		t.Fatal(err)
	}
	var census Census
	if err := json.Unmarshal(data, &census); err != nil {
		t.Fatalf("the census is not the JSON of a Census: %v\n%s", err, data)
	}
	// The page behind the dialog is inert, with five small lines and a button of 20 px: none of them counts. The dialog has
	// one of each, which the census names.
	if census.Helpers != 1 || len(census.HelperLines) != 1 || !strings.Contains(census.HelperLines[0], "The one small line of the dialog") {
		t.Errorf("the small lines are %d, %q, want the one of the dialog\n%s", census.Helpers, census.HelperLines, data)
	}
	if census.Targets.Under24 != 1 || len(census.Targets.Small) != 1 || !strings.Contains(census.Targets.Small[0], `"Close" 20x20`) {
		t.Errorf("the controls under 24 px are %d, %q, want the button of the dialog\n%s", census.Targets.Under24, census.Targets.Small, data)
	}
}
