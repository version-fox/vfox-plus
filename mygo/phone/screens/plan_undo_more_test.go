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

package screens

// The bar that says what the undo of a plan left as it is names the first four of the commands and counts the others, as the desktop and
// the web interface say it: "Not undone: A: reason, B: reason, C: reason, D: reason, and 2 more". It grew with every command it named
// before, so that a plan of many commands made a bar that was taller than the window, which the person could not read to its end.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// planManySkips are the first n of nine commands that the undo of a plan leaves as they are, in the order that the computer gives them:
// an installation that added more than one version, a use whose version before was not read, an installation of a name that vfox does
// not take (said in vfox's own words) and a use whose version before was not read, which are the four that the bar names, and five more
// that it counts and does not name.
func planManySkips(n int) []remote.PlanSkipped {
	return append(planSkips(),
		remote.PlanSkipped{Task: 4, Line: "vfox install python@3.12", Reason: remote.PlanSkipInvalid, Message: `version "3.12" is not a name that vfox takes`},
		remote.PlanSkipped{Task: 5, Line: "vfox use --global python@3.12", Reason: remote.PlanSkipUnknown},
		remote.PlanSkipped{Task: 6, Line: "vfox install java@21", Reason: remote.PlanSkipAmbiguous},
		remote.PlanSkipped{Task: 7, Line: "vfox use --global java@21", Reason: remote.PlanSkipUnknown},
		remote.PlanSkipped{Task: 8, Line: "vfox install golang@1.23", Reason: remote.PlanSkipAmbiguous},
		remote.PlanSkipped{Task: 9, Line: "vfox use --global golang@1.23", Reason: remote.PlanSkipUnknown},
		remote.PlanSkipped{Task: 10, Line: "vfox install deno@2.1", Reason: remote.PlanSkipAmbiguous},
	)[:n]
}

// planSkipWords are the words of the bar in each language, written out whole: how its message begins, what joins the items of its list,
// the first four commands of planManySkips as the bar tells them, and the end of the list by the number of the commands that come after
// the fourth (none, then one more, and so on up to the five that nine make).
var planSkipWords = map[i18n.Language]struct {
	begin, separator string
	items            [4]string
	more             [6]string
}{
	i18n.English: {
		begin: "Not undone: ", separator: ", ",
		items: [4]string{
			"vfox install nodejs@22: it added more than one version",
			"vfox use --global nodejs@22: what was there before was not read",
			`vfox install python@3.12: version "3.12" is not a name that vfox takes`,
			"vfox use --global python@3.12: what was there before was not read",
		},
		more: [6]string{"", "and 1 more", "and 2 more", "and 3 more", "and 4 more", "and 5 more"},
	},
	i18n.Chinese: {
		begin: "未撤销：", separator: "、",
		items: [4]string{
			"vfox install nodejs@22：它添加了不止一个版本",
			"vfox use --global nodejs@22：之前的状态没有读到",
			`vfox install python@3.12：version "3.12" is not a name that vfox takes`,
			"vfox use --global python@3.12：之前的状态没有读到",
		},
		more: [6]string{"", "另有 1 条", "另有 2 条", "另有 3 条", "另有 4 条", "另有 5 条"},
	},
}

// planSkipsToldOf is what the bar says of the first n commands of planManySkips in language: the first four, or as many as there are, and
// where there are more, the end of the list that counts them, joined as the items before it are.
func planSkipsToldOf(language i18n.Language, n int) string {
	words := planSkipWords[language]
	told := words.begin + strings.Join(words.items[:min(n, 4)], words.separator)
	if n > 4 {
		told += words.separator + words.more[n-4]
	}
	return told
}

// Four commands are named and nothing is counted; five are the first four and "and 1 more"; nine are the same four and "and 5 more", in
// either language, the four in the order that the computer gives them and the end of the list joined by the separator of the language as
// the items before it are. The commands after the fourth are not named.
func TestTheUndoOfAPlanNamesTheFirstFourCommandsItLeftAndCountsTheRest(t *testing.T) {
	for _, language := range []i18n.Language{i18n.English, i18n.Chinese} {
		t.Run(string(language), func(t *testing.T) {
			i18n.SetLanguage(language)
			t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
			for n := 1; n <= 9; n++ {
				if got, want := planSkippedText(planManySkips(n)), planSkipsToldOf(language, n); got != want {
					t.Errorf("%d commands are told as %q, want %q", n, got, want)
				}
			}
		})
	}
}

// The bar is the same where the computer answers a long list and the window shows it: the first four commands, how many more there are
// where there are more, and nothing of the others. It stays until it is dismissed, however many commands it says: what it says is what the
// person is not to lose.
func TestTheBarThatSaysWhatTheUndoLeftNamesFourCommandsSaysHowManyMoreAndStaysUntilClosed(t *testing.T) {
	for _, window := range planUndoWindows {
		for _, n := range []int{4, 5, 9} {
			t.Run(fmt.Sprintf("%s/%d", window.language, n), func(t *testing.T) {
				skips := planManySkips(n)
				f := availNewComputer(t)
				f.undoes(remote.PlanTasks{Tasks: planTakenBack(), Undone: []int{1, 2, 3, 4, 5, 6, 7, 8, 9}, Skipped: skips})
				_, tt := planUndoWindow(t, f, window)
				said := planSkipsToldOf(window.language, n)
				availWaitText(t, tt, said)
				for _, text := range tt.Texts() {
					for _, skip := range skips[min(n, 4):] {
						if strings.Contains(text, skip.Line) {
							t.Errorf("the frame names %q, which is not among the first four commands; it says %q", skip.Line, text)
						}
					}
				}
				closedByHand(t, tt, window, said)
			})
		}
	}
}

// closedByHand checks that the bar that says said is there a minute on, and that the person closes it.
func closedByHand(t *testing.T, tt *ui.Tester, window phoneWindow, said string) {
	t.Helper()
	tt.Advance(time.Minute)
	if !hasText(tt, said) {
		t.Fatalf("the bar went by itself; the frame shows %q", tt.Texts())
	}
	if err := tt.Click(i18n.TextIn(window.language, "actionClose")); err != nil {
		t.Fatalf("closing the bar: %v; the frame shows %q", err, tt.Texts())
	}
	tt.Advance(time.Second)
	if hasText(tt, said) {
		t.Errorf("the bar is there after it was closed; the frame shows %q", tt.Texts())
	}
}

// planSnackHeights are the heights of the bar, in dp as it is drawn, in the narrowest window at the largest text (360 by 780 dp, text at
// 200 %), for four of the commands of planManySkips and for nine of them. A line of its text is 40 dp, the 20 dp of the body text of the
// theme at that scale, and the bar is its lines and 6 dp above and below them (kit/snackbar.go). Beside its button that closes it, in English
// the four are 15 lines and 612 dp, and the nine, which are the four and the line that counts the others, 16 lines and 652 dp, 84 % of the
// window; in Chinese the four are 14 lines and 572 dp, and the nine 15 lines and 612 dp. A bar that named every command is taller than the
// 780 dp of the window: without that button it was 27 lines and 1092 dp at nine of them in English, and 23 lines and 932 dp in Chinese.
var planSnackHeights = map[i18n.Language]struct{ four, nine float32 }{
	i18n.English: {four: 612, nine: 652},
	i18n.Chinese: {four: 572, nine: 612},
}

// The bar of nine commands is no taller than the bar of four and one line, in the narrowest window at the largest text, in either
// language, and the bar of five, six or nine are all as tall: the commands that the bar does not name cost it nothing, and what counts
// them costs it one line at most. The numbers are those of planSnackHeights, where four is what is measured of four commands and the
// bound is that and a line.
func TestTheBarThatSaysWhatTheUndoLeftIsNoTallerAtNineCommandsThanAtFourAndALine(t *testing.T) {
	for _, window := range []phoneWindow{narrowestWindow, {360, 780, 2, i18n.Chinese, false}} {
		t.Run(string(window.language), func(t *testing.T) {
			// A line of the text of the bar, as the theme draws it at this scale.
			line := kit.Type(kit.BodyMedium).Line * window.scale
			if line != 40 {
				t.Fatalf("a line of the text of the bar is %.0f dp, the heights of planSnackHeights are of 40 dp", line)
			}
			heightOf := func(n int) float32 {
				skips := planManySkips(n)
				f := availNewComputer(t)
				f.undoes(remote.PlanTasks{Tasks: []remote.Task{}, Undone: []int{1, 2, 3, 4, 5, 6, 7, 8, 9}, Skipped: skips})
				_, tt := planUndoWindow(t, f, window)
				said := planSkippedText(skips)
				availWaitText(t, tt, said)
				// The bar rises into its place on a spring, which is at rest within a second.
				tt.Advance(time.Second)
				box, ok := tt.Find(said)
				if !ok {
					t.Fatalf("the frame does not show %q; it shows %q", said, tt.Texts())
				}
				return box.H
			}
			want := planSnackHeights[window.language]
			four, nine := heightOf(4), heightOf(9)
			if four != want.four {
				t.Errorf("the bar of four commands is %.0f dp tall, want the %.0f dp that the bound is derived from", four, want.four)
			}
			if limit := four + line; nine > limit {
				t.Errorf("the bar of nine commands is %.0f dp tall, which is more than the %.0f dp of four and a line of %.0f dp", nine, four, line)
			}
			if nine != want.nine {
				t.Errorf("the bar of nine commands is %.0f dp tall, want %.0f dp", nine, want.nine)
			}
			for _, n := range []int{5, 6} {
				if got := heightOf(n); got != nine {
					t.Errorf("the bar of %d commands is %.0f dp tall and that of nine %.0f dp: the number of the commands changes the height", n, got, nine)
				}
			}
			if size := float32(window.height); nine >= size {
				t.Errorf("the bar of nine commands is %.0f dp tall, in a window that is %.0f dp", nine, size)
			}
		})
	}
}
