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
	"time"

	"github.com/egoist/mygo/ui"
)

// Arrivals numbers the parts of a page that come in together, in the order that they are made in, which is the order of the page: the first
// of them (StaggerMax of them at the most) settles in first, StaggerStep before the next (Rise). A page has one, which the parts that it is
// made of ask for their turn; it is made with the page, and a page that is made again has another. A part that is made later than
// EntranceBurst after the first is no part of the arrival of the page: what a page makes as it is shown, and what its data brings while it is
// awake for its entrance, settles in one after another, and what comes later (a section that a slow answer brings, a row that a change adds)
// is in its place at once, or grows in where it is a row of a list (CollapseRows).
type Arrivals struct {
	made  int
	first time.Time
}

// Next is the index of the part that is made now among those that come in together, and whether it comes in with the page.
func (n *Arrivals) Next() (index int, with bool) {
	now := ui.Current().Now()
	if n.made == 0 {
		n.first = now
	}
	n.made++
	return n.made - 1, now.Sub(n.first) <= EntranceBurst
}

// Rise has the element, the next part of its page, come in on its turn (RiseIn): it rises into its place on the default spatial spring,
// StaggerStep after the part before it, and is in its place at once where the theme or the desktop asks for less motion, where it is one of
// those that come after the eighth, and where it comes after the page was shown. None of the parts fades: each is as wide as the page, or as
// large as a picture, and a fade would draw it into a layer as large as it for as long as it fades, and leave the toolkit's scratch image of
// that size behind (docs/en/dev/memory.md#motion-and-memory). The element may not have a pose of its own: what holds a control is given it,
// and not the control. It returns the element.
func (n *Arrivals) Rise(k Ctx, el ui.Element) ui.Element {
	index, with := n.Next()
	if !with {
		return el
	}
	return RiseIn(k, el, index)
}

// Block holds what build makes in a column that comes in on its turn, rising (risingBlock), for what is large or has a pose of its
// own, such as a picture.
func (n *Arrivals) Block(k Ctx, build func()) ui.Element {
	return n.block(k, ui.Column().Children(build))
}

// Section holds what build makes in a SectionColumn that comes in on its turn, rising (risingBlock): a section of a page, as wide as the page. What
// build makes is made before the section takes its turn, as it is for the sections that RisingSection numbers by hand.
func (n *Arrivals) Section(k Ctx, build func()) ui.Element {
	return n.block(k, SectionColumn(build))
}

// block is Rise for what is as large as a section or a picture (risingBlock).
func (n *Arrivals) block(k Ctx, el ui.Element) ui.Element {
	index, with := n.Next()
	if !with {
		return el
	}
	return Pose(el, risingBlock(k, index))
}
