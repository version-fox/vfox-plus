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

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// chipped is a window with a filter chip, and a chip after it, which the tests turn on and off.
type chipped struct {
	*tested
	on *ui.Signal[bool]
}

func newChipped(t *testing.T, reduced bool) *chipped {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	on := ui.NewSignal(false)
	tester := newTester(t, env, func(k Ctx) {
		ui.Row().Style(s.Padding(16), s.Gap(8), s.Align(s.Start)).Children(func() {
			FilterChip(k, func() ChipSpec {
				return ChipSpec{ID: "java", Label: "Java", Selected: on.Get(), OnClick: func() { on.Set(!on.Peek()) }}
			})
			FilterChip(k, ChipSpec{ID: "node", Label: "Node", OnClick: func() {}})
		})
	}, 300, 100, motionOptions(reduced))
	h := &tested{t: t, env: env, tester: tester}
	tester.Frame()
	tester.Advance(time.Second)
	return &chipped{tested: h, on: on}
}

// leftOf is where the element starts, in dp from the left of the window, as the layout gave it.
func leftOf(el ui.Element) float32 { return el.LayoutBounds().X }

// labels are the element of the label of the chip, and the element of the label of the chip after it.
func (h *chipped) labels() (java, node ui.Element) {
	for _, n := range h.nodes() {
		if n.Role == RoleText && n.Text == "Java" {
			java = n.El
		}
		if n.Role == RoleText && n.Text == "Node" {
			node = n.El
		}
	}
	return java, node
}

// The check mark of a filter chip widens it as it is turned on: the label glides to the right by the room that the check takes, and the
// chip after it follows, on the fast spatial spring; and as it is turned off the room is taken back the same way. Nothing draws a
// layer. Where the desktop asks for less motion the label is at its place at once.
func TestTheCheckMarkOfAFilterChipWidensItOnASpring(t *testing.T) {
	h := newChipped(t, false)
	java, node := h.labels()
	start, nodeStart := leftOf(java), leftOf(node)
	layers := h.tester.Stats().Layers
	h.on.Set(true)
	var label, after []float32
	for range 40 {
		h.tester.Advance(0)
		label, after = append(label, leftOf(java)), append(after, leftOf(node))
	}
	h.tester.Advance(time.Second)
	end, nodeEnd := leftOf(java), leftOf(node)
	room := end - start
	if room < chipIcon || room > chipIcon+10 {
		t.Fatalf("the label moved by %.1f dp, where the check takes %d and its margin 8", room, chipIcon)
	}
	if nodeEnd-nodeStart < room-0.5 || nodeEnd-nodeStart > room+0.5 {
		t.Errorf("the chip after it moved by %.1f dp, where the label moved by %.1f", nodeEnd-nodeStart, room)
	}
	moving, most := 0, start
	for _, x := range label {
		if x > start+0.5 && x < end-0.5 {
			moving++
		}
		most = max(most, x)
	}
	if moving < 3 {
		t.Errorf("the label was seen between its places in %d frames, and not at once: %.1f", moving, label)
	}
	if label[0] > start+room*0.8 {
		t.Errorf("the label is %.1f dp on its way in the first frame after the click, where it goes %.1f: it did not start at once", label[0]-start, room)
	}
	// The room that the check takes cannot be more than it is: the label comes to its place and does not go past it.
	if most > end+0.5 {
		t.Errorf("the label goes to %.1f dp past its place, where the room of the check cannot be more than it is", most-end)
	}
	if after[len(after)/2] < nodeStart || after[0] > nodeEnd+0.5 {
		t.Errorf("the chip after it does not follow: %.1f", after)
	}
	if got := h.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("the chip made %d layers as its check came, and none may be made", got)
	}

	h.on.Set(false)
	var back []float32
	for range 40 {
		h.tester.Advance(0)
		back = append(back, leftOf(java))
	}
	h.tester.Advance(time.Second)
	between := 0
	for _, x := range back {
		if x > start+0.5 && x < end-0.5 {
			between++
		}
	}
	if between < 3 || leftOf(java) < start-0.1 || leftOf(java) > start+0.1 {
		t.Errorf("the label was seen between its places in %d frames as the check went, and ends at %.1f from %.1f: %.1f", between, leftOf(java), start, back)
	}
	before := h.tester.Stats().Frames
	h.tester.Advance(2 * time.Second)
	if n := h.tester.Stats().Frames - before; n != 0 || h.tester.FrameRequested() {
		t.Errorf("%d frames were drawn in the two seconds after the chip was still (requested %v)", n, h.tester.FrameRequested())
	}
}

func TestTheCheckMarkOfAFilterChipWidensItAtOnceWhereNothingMoves(t *testing.T) {
	h := newChipped(t, true)
	java, _ := h.labels()
	start := leftOf(java)
	h.on.Set(true)
	h.tester.Frame()
	h.tester.Frame()
	if got := leftOf(java) - start; got < chipIcon {
		t.Errorf("the label moved by %.1f dp two frames after the filter came on, where nothing moves, and the check takes %d", got, chipIcon)
	}
}
