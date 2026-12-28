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

// The words of a title and its count are one thing that the applications say, and read from one value. Where they are two signals, each write of one runs what follows it at once, so that
// between the two the words say one number and the count another, which no line writes: the title is the plain one then, and the line that the second write makes is a new one, whose number is
// in its place at once, with no roll. Written together, as an event handler writes them, they are one change, and the number rolls.

import (
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestATitleAndItsCountThatAreSetOneAfterTheOtherHaveThePlainTitleInBetween(t *testing.T) {
	env := testEnv(t, false)
	words, count := ui.NewSignal("12 more queued"), ui.NewSignal(12)
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(16), k.Background(k.Colors().Surface)).Children(func() {
			ui.Column().Children(func() {
				ListItem(k, func() ListItemSpec {
					return ListItemSpec{ID: "queued", Position: PosSingle, Title: words.Get(), TitleCount: count.Get}
				})
				GroupHeader(k, words.Get, nil, TitleCount(count.Get))
			})
			ui.Row().Children(func() {
				Button(k, ButtonSpec{ID: "both", Label: "Both", OnClick: func() {
					words.Set("14 more queued")
					count.Set(14)
				}})
			})
		})
	}, 360, 300, motionOptions(false))
	tester.Advance(time.Second)

	// titles are the texts of the census that are the titles (the label of the button is no title of anything): the one of the item and the one of the group, with the number that each rolls.
	titles := func() (said, rolls []string) {
		for _, n := range env.Reg.Snapshot(tester.Frame) {
			if n.Role == RoleText && n.Visible() && n.Text != "Both" {
				said, rolls = append(said, n.Text), append(rolls, n.Counted)
			}
		}
		return said, rolls
	}
	// regions are where the two titles are drawn.
	regions := func() []ui.Rect {
		var out []ui.Rect
		for _, n := range env.Reg.Snapshot(tester.Frame) {
			if n.Role == RoleText && n.Visible() && n.Text != "Both" {
				out = append(out, around(n.Rect, 24))
			}
		}
		return out
	}
	want := func(when, text, rolls string) {
		t.Helper()
		said, roll := titles()
		if len(said) != 2 || said[0] != text || said[1] != text || roll[0] != rolls || roll[1] != rolls {
			t.Errorf("%s: the titles say %q and roll %q, want both to say %q and to roll %q", when, said, roll, text, rolls)
		}
	}
	// moved says in how many of the frames that follow each title is not what it was in the frame before.
	moved := func() []int {
		places := regions()
		last, out := make([]*image.RGBA, len(places)), make([]int, len(places))
		for i, r := range places {
			last[i] = crop(tester.Image(), r)
		}
		primSteps(tester, 30, func() {
			img := tester.Image()
			for i, r := range places {
				if now := crop(img, r); primDifferences(now, last[i]) != 0 {
					out[i]++
					last[i] = now
				}
			}
		})
		return out
	}
	want("at first", "12 more queued", "12")

	// The words say 13 while the count is 12: the plain title, in both.
	words.Set("13 more queued")
	want("after the words alone", "13 more queued", "")
	// The count catches up: the line is made new, and its number is where it is at once, and nothing rolls.
	count.Set(13)
	want("after the count", "13 more queued", "13")
	if got := moved(); got[0] != 0 || got[1] != 0 {
		t.Errorf("after the two writes, one after the other, the titles moved in %v frames, where they are made new with their number in place", got)
	}
	primRests(t, tester, "the titles after two writes")

	// The two written together, in the handler of a click, are one change: the number rolls.
	if err := tester.Click("Both"); err != nil {
		t.Fatal(err)
	}
	want("after the two at once", "14 more queued", "14")
	if got := moved(); got[0] < 6 || got[1] < 6 {
		t.Errorf("after the two were written together the titles moved in %v frames, six at the least for each", got)
	}
	// The press of the button outlasts the roll.
	tester.Advance(3 * time.Second)
	primRests(t, tester, "the titles after they were written together")
}
