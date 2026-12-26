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

package kit

// The pictures of the counted labels are compared with the pictures of the text that says them whole, which holds where the digits of the font
// are all as wide: a counter sets each digit as wide as the widest, and a text sets each as wide as it is. Where they are not, those tests skip
// (needTabular), as they must on a machine whose fonts are whatever the person has. The kit embeds no font: it asks for UIFamilies, which
// fontconfig resolves, and the Linux jobs of the workflow install the fonts that it resolves to (fonts-ubuntu, fonts-noto-cjk). A runner image that
// changed what the list resolves to would turn all of those tests off and show only skips, and the code that they were written for would be
// untested without a build that says so: on the Linux runner of CI the digits that are not all as wide are a failure, in one test of their own.

import (
	"os"
	"runtime"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tabularDigits says whether the digits 0 to 9 are all as wide as the measure says, and where they are not, the first that is not as wide as
// the 0, its width, and the width of the 0.
func tabularDigits(measure func(text string) float32) (ok bool, digit rune, width, first float32) {
	first = measure("0")
	for d := '1'; d <= '9'; d++ {
		if w := measure(string(d)); w != first {
			return false, d, w, first
		}
	}
	return true, 0, 0, first
}

// digitsOutcome is what the tests of the counted labels do where the digits are or are not all as wide.
type digitsOutcome int

const (
	// digitsRun is that the digits are all as wide: the tests run.
	digitsRun digitsOutcome = iota
	// digitsSkip is that they are not, on a machine of a person, or on a system whose fonts the workflow does not choose: the tests skip.
	digitsSkip
	// digitsFail is that they are not on the Linux runner of CI, whose fonts the workflow installs: the build is red.
	digitsFail
)

// digitsOutcomeOf is the outcome for digits that are all as wide or not, on an operating system, where ci is the value of the CI variable of the environment
// (the runners of GitHub set it, and a person's machine does not).
func digitsOutcomeOf(tabular bool, goos, ci string) digitsOutcome {
	switch {
	case tabular:
		return digitsRun
	case goos == "linux" && ci != "":
		return digitsFail
	}
	return digitsSkip
}

// The outcome is the one that the build needs: the digits that are not all as wide skip the tests everywhere but on the Linux runner of CI,
// where they fail, and digits that are all as wide never do either.
func TestTheDigitsThatAreNotAllAsWideFailOnTheLinuxRunnerOfCIAndSkipAnywhereElse(t *testing.T) {
	for _, c := range []struct {
		tabular bool
		goos    string
		ci      string
		want    digitsOutcome
	}{
		{true, "linux", "true", digitsRun}, {true, "linux", "", digitsRun}, {true, "windows", "true", digitsRun}, {true, "darwin", "", digitsRun},
		{false, "linux", "true", digitsFail}, {false, "linux", "1", digitsFail},
		{false, "linux", "", digitsSkip}, {false, "darwin", "true", digitsSkip}, {false, "windows", "true", digitsSkip}, {false, "windows", "", digitsSkip},
	} {
		if got := digitsOutcomeOf(c.tabular, c.goos, c.ci); got != c.want {
			t.Errorf("digits all as wide %v on %s with CI=%q: the outcome is %d, want %d", c.tabular, c.goos, c.ci, got, c.want)
		}
	}
}

// A font whose digits are not all as wide is found out by the measure that the tests make, whichever digit is the one: narrower than the 0, as the 1 of
// a proportional font is, or wider.
func TestTheDigitsOfAFontThatSetsOneOfThemAnotherWidthAreFoundOut(t *testing.T) {
	width := func(by map[string]float32) func(string) float32 {
		return func(text string) float32 {
			if w, ok := by[text]; ok {
				return w
			}
			return 8
		}
	}
	for _, c := range []struct {
		name         string
		measure      func(string) float32
		ok           bool
		digit        rune
		width, first float32
	}{
		{"all as wide", width(nil), true, 0, 0, 8},
		{"a narrow 1", width(map[string]float32{"1": 5}), false, '1', 5, 8},
		{"a wide 9", width(map[string]float32{"9": 8.5}), false, '9', 8.5, 8},
		{"a narrow 0", width(map[string]float32{"0": 7}), false, '1', 8, 7},
		{"a narrow 4 and a narrow 7", width(map[string]float32{"4": 6, "7": 6}), false, '4', 6, 8},
	} {
		ok, digit, got, first := tabularDigits(c.measure)
		if ok != c.ok || digit != c.digit || got != c.width || first != c.first {
			t.Errorf("%s: tabularDigits says %v, %q, %v, %v; want %v, %q, %v, %v", c.name, ok, digit, got, first, c.ok, c.digit, c.width, c.first)
		}
	}
}

// The digits of the font that the windows draw in are all as wide, in each style of the counted labels at each size of the text that the
// tests draw them at, and where they are not on the Linux runner of CI this test fails, and not the tests of the counted labels, which skip: a
// font of the runner image that is not the one that the workflow installs is a red build, and not a suite that is turned off.
func TestTheDigitsOfTheFontAreAllAsWideOnTheRunnerOfCI(t *testing.T) {
	var skipped bool
	for _, scale := range []float32{1, 1.5, 2, 2.25} {
		w := newWrapWindow(t, wrapControls[0], "0", 0, scale, false, 300, 100)
		k := Ctx{Env: w.env}
		for name, style := range map[string]TextStyle{"the label of a button": Type(LabelLarge), "a line": Type(BodyMedium), "the title of an item": Type(BodyLarge), "the title of a group": Type(TitleSmall)} {
			ok, digit, width, first := tabularDigits(func(text string) float32 { m, _ := k.Measure(text, style, scale, 0); return m })
			switch digitsOutcomeOf(ok, runtime.GOOS, os.Getenv("CI")) {
			case digitsFail:
				t.Errorf("%s at a text scale of %v: the 0 is %v dp wide and the %c is %v dp, in the font that %q resolves to: the tests of the counted labels skip where the digits are not all as wide, and on this runner that would turn them all off; the workflow installs fonts-ubuntu and fonts-noto-cjk for the font that they are written for", name, scale, first, digit, width, UIFamilies)
			case digitsSkip:
				skipped = true
			}
		}
	}
	if skipped {
		t.Skipf("the digits of the font that %q resolves to are not all as wide on %s, and the tests of the counted labels skip here", UIFamilies, runtime.GOOS)
	}
}

// A counter sets every digit in the same room on every system. It asks for the figures that are all as wide (digitAttrs), which has the 1, the
// narrowest of proportional figures, take the room of the 0: the system fonts of macOS and of Windows' Medium weight have proportional figures
// where they are not asked for. And it gives each digit the room of the widest, which a font that was asked may still not have them all as wide:
// Segoe UI Semibold, which Windows draws a Medium weight with, leaves its 7 narrower than its other digits.
//
// The fonts of the machines that run the tests cannot be counted on to show either, as the digits of the Linux fonts are all as wide
// whether asked or not: the widths here are those of a font that has them only where they are asked for, and a 7 that is narrower
// still.
func TestACounterSetsEveryDigitInTheSameRoomOnEverySystem(t *testing.T) {
	const zero, narrow, seven = 8, 5, 6
	for _, scale := range []float32{1, 2} {
		for _, style := range []TextStyle{Type(LabelLarge), Type(BodyLarge), Type(TitleSmall)} {
			for d := '0'; d <= '9'; d++ {
				if got := s.Resolve(counterAttrs(style, scale, d)).FontFeatures(); got != "tnum" {
					t.Errorf("the %c of a counter is shaped with the features %q, and not the figures that are all as wide", d, got)
				}
			}
			if got := s.Resolve(counterAttrs(style, scale, 'x')).FontFeatures(); got != "" {
				t.Errorf("what is no digit is shaped with the features %q", got)
			}
			asked := map[string]string{}
			c := &counting{widths: map[rune]float32{}, layouts: map[rune]*ui.TextLayout{}, measure: func(text string, attrs s.Attr) float32 {
				asked[text] = s.Resolve(attrs).FontFeatures()
				switch {
				case text == "7":
					return seven
				case text == "1" && asked[text] != "tnum":
					return narrow
				}
				return zero
			}}
			for d := '0'; d <= '9'; d++ {
				if got := c.width(Ctx{}, style, scale, d); got != zero {
					t.Errorf("a style of %v dp at a text scale of %v: the %c of a counter has %v dp of room, and the widest digit is %v dp", style.Size, scale, d, got, zero)
				}
				if asked[string(d)] != "tnum" {
					t.Errorf("the %c of a counter is measured with the features %q, and drawn with others", d, asked[string(d)])
				}
			}
		}
	}
}

// The font that the windows draw in, as it is asked for the figures that are all as wide, sets the 1 and the 0 of a counter in one
// room, where the font has such figures; on the runners of CI, whose fonts have them, it must.
func TestTheFontSetsTheFiguresThatACounterAsksForAsWide(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		w := newWrapWindow(t, wrapControls[0], "0", 0, scale, false, 300, 100)
		k := Ctx{Env: w.env}
		for _, style := range []TextStyle{Type(LabelLarge), Type(BodyLarge), Type(TitleSmall)} {
			glyph := func(d rune) float32 { width, _ := k.shape(string(d), digitAttrs(style, scale), 0); return width }
			if zero, one := glyph('0'), glyph('1'); one != zero {
				if os.Getenv("CI") == "" {
					t.Skipf("the font that %q resolves to has no figures that are all as wide", UIFamilies)
				}
				t.Errorf("a style of %v dp at a text scale of %v: the 1 of a counter is %v dp wide and its 0 is %v dp on %s: the figures that are all as wide were not set", style.Size, scale, one, zero, runtime.GOOS)
			}
		}
	}
}
