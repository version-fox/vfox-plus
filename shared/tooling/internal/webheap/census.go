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
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/chromedp/chromedp"
)

// Census is the census of one screen of the web interface, as audit.js takes it: what a person reads there, and what
// could not be read. `webheap -audit` writes it as it comes, and `vfxtool web-check` holds every screen to the budgets of
// the design system with Over.
type Census struct {
	Dark  bool `json:"dark"`
	Width int  `json:"width"`
	Words int  `json:"words"`
	Prose struct {
		Blocks  int      `json:"blocks"`
		Words   int      `json:"words"`
		Longest []string `json:"longest"`
	} `json:"prose"`
	Helpers     int      `json:"helpers"`
	HelperLines []string `json:"helperLines"`
	Contrast    struct {
		Measured int        `json:"measured"`
		Failing  int        `json:"failing"`
		Worst    []Contrast `json:"worst"`
	} `json:"contrast"`
	RowsWithTwoActions int            `json:"rowsWithTwoActions"`
	TwoActionRows      []string       `json:"twoActionRows"`
	Wallpaper          []string       `json:"wallpaper"`
	OffScale           map[string]int `json:"offScale"`
	OffScaleTexts      []string       `json:"offScaleTexts"`
	Targets            struct {
		Total   int      `json:"total"`
		Under24 int      `json:"under24"`
		Under40 int      `json:"under40"`
		Small   []string `json:"small"`
	} `json:"targets"`
	Overflow bool     `json:"overflow"`
	Cut      []string `json:"cut"`
	Sticking []string `json:"sticking"`
}

// Contrast is a text that is under the contrast of WCAG AA, with the contrast that it has and the element that it is in.
type Contrast struct {
	Ratio float64 `json:"ratio"`
	Text  string  `json:"text"`
	At    string  `json:"at"`
}

// TakeCensus takes the census of the page that the tab shows, and gives it with the JSON that audit.js wrote. It changes
// nothing in the page.
func TakeCensus(tab context.Context) (Census, string, error) {
	written, err := chromedp.Run(tab, chromedp.Evaluate[string](auditScript))
	if err != nil {
		return Census{}, "", fmt.Errorf("taking the census: %w", err)
	}
	var census Census
	if err := json.Unmarshal([]byte(written), &census); err != nil {
		return Census{}, written, fmt.Errorf("reading the census: %w", err)
	}
	return census, written, nil
}

// The budgets of the copy of a screen (docs/en/dev/design-system.md, "Budgets"): the sentences of eight words or more, and
// the small lines of four words or more.
const (
	proseBudget   = 3
	helpersBudget = 3
)

// Over says which budgets of the design system (docs/en/dev/design-system.md, "Budgets") the screen is over, each with what
// makes it so, and nothing when it holds. A screen in Chinese is held to the budgets of the layout, and not to the two of
// the copy, which count a character of Han as a word.
func (c Census) Over(chinese bool) []string {
	var over []string
	add := func(format string, args ...any) { over = append(over, fmt.Sprintf(format, args...)) }
	if c.Contrast.Failing > 0 {
		worst := make([]string, len(c.Contrast.Worst))
		for i, text := range c.Contrast.Worst {
			worst[i] = fmt.Sprintf("%.2f:1 %q at %s", text.Ratio, text.Text, text.At)
		}
		add("%d texts under the contrast of WCAG AA (4.5:1, 3:1 for large text): %s", c.Contrast.Failing, strings.Join(worst, "; "))
	}
	if c.Overflow {
		add("the page is wider than its window")
	}
	if c.Targets.Under24 > 0 {
		add("%d controls under 24 px: %s", c.Targets.Under24, strings.Join(c.Targets.Small, "; "))
	}
	if len(c.OffScale) > 0 {
		sizes := make([]string, 0, len(c.OffScale))
		for size, count := range c.OffScale {
			sizes = append(sizes, size+" px ("+strconv.Itoa(count)+")")
		}
		sort.Strings(sizes)
		add("sizes off the type scale, %s: %s", strings.Join(sizes, ", "), strings.Join(c.OffScaleTexts, "; "))
	}
	if c.RowsWithTwoActions > 0 {
		add("%d rows of a list with two buttons that have words on them: %s", c.RowsWithTwoActions, strings.Join(c.TwoActionRows, "; "))
	}
	if len(c.Wallpaper) > 0 {
		add("lists in which three rows or more start with the same icon: %s", strings.Join(c.Wallpaper, ", "))
	}
	if !chinese && c.Prose.Blocks > proseBudget {
		add("%d sentences of eight words or more, where %d may be: %s", c.Prose.Blocks, proseBudget, strings.Join(c.Prose.Longest, "; "))
	}
	if !chinese && c.Helpers > helpersBudget {
		add("%d small lines of four words or more, where %d may be: %s", c.Helpers, helpersBudget, strings.Join(c.HelperLines, "; "))
	}
	if len(c.Cut) > 0 {
		add("titles and texts of controls that an ellipsis cuts short: %s", strings.Join(c.Cut, "; "))
	}
	if len(c.Sticking) > 0 {
		add("controls and texts that a row of a list holds beyond its padding: %s", strings.Join(c.Sticking, "; "))
	}
	return over
}

// Tabs are the pages that -tab opens, in order.
func Tabs() []string { return append([]string(nil), tabs...) }

// Scenes are the scenes that -scene plays, by name, in order.
func Scenes() []string { return sceneNames() }

// Play plays the scene of the name in the page of the tab, as -scene does, and fails when the page does not show what a step
// waits for before ctx ends.
func Play(ctx, tab context.Context, name string) error {
	if _, known := scenes[name]; !known {
		return fmt.Errorf("no scene %q (want one of %s)", name, strings.Join(sceneNames(), ", "))
	}
	return (&session{page: tab}).play(ctx, name)
}
