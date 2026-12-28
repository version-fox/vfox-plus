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

package picture

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// narrowPicture is the width of the window in dp below which the pictures are
// drawn for a narrow one.
const narrowPicture = 560

// textLimit is how much the text of a picture grows with the text of the
// interface: beyond it, names meet one another, and what the pictures say is
// beside them in text that grows without limit.
const textLimit = 1.3

// textScale is the scale of the text of a picture, which follows the theme.
func textScale(k kit.Ctx) float32 { return min(max(k.TextScale(), 1), textLimit) }

// canvas is the element that a picture is drawn on, on which the toolkit sets
// text as at 100 %: it sets no line of a canvas lower than a line of the text of
// the theme, which grows with the text of the system without limit, while the text
// of a picture, which the picture scales itself, grows to 130 % at the most
// (textLimit). The theme of mygo's that it is given is that of the theme that was
// chosen (kit.Env.Chosen): while the colours of the window flow to it the picture
// is drawn again in each frame, in the colours of the theme of the window as they are
// (present), and no theme of mygo's is made for it in each of them.
func canvas(k kit.Ctx) ui.Element {
	return ui.Themed(func() *ui.Theme {
		kt := k.Env.Chosen()
		theme := *kt.UI()
		theme.FontSize /= max(kt.TextScale, 1)
		return &theme
	}).Style(s.Background(s.Transparent))
}

// drawing is told as a picture begins to draw a frame, and answers with what it is told as the frame ends: the tests time and
// count the frames that the pictures draw with it (Drawings, TimedDrawings). It does nothing in the application.
var drawing = func() func() { return nothing }

// nothing is what the picture does as a frame ends, in the application.
func nothing() {}

// present makes el the picture that draw draws: the census knows it by its name as a button where it reacts to a click,
// and the ring of the keyboard focus is around it. Each frame that it draws is counted, in the build of the end-to-end
// scenarios (see frames_e2e.go), which read how many frames a picture drew from the automation tree.
func present(k kit.Ctx, el ui.Element, name func() string, clicks bool, draw func(p *ui.Painter, r ui.Rect)) {
	role := kit.Role("")
	if clicks {
		role = kit.RoleButton
		// mygo 1.0 does not take what can be focused and clicked for a button, as 0.11 did: assistive technology is told.
		el.Role(ui.RoleButton)
	}
	counted := frameCounter(el)
	kit.Draws(k, el, role, name, func(p *ui.Painter, r ui.Rect) {
		ended := drawing()
		counted()
		draw(p, r)
		ended()
	})
	ring := k.Colors().Secondary
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if el.FocusVisible() {
			kit.DrawFocusRing(p, r, kit.Uniform(kit.CornerExtraLarge), k.Now(ring))
		}
	})
	ui.Effect(func() {
		el.FocusVisible()
		el.Repaint()
	})
	// The pictures take their colours from the theme as they draw: each frame of a flow of colours, in which the theme is another one, paints them
	// again, where the theme of mygo's that they are given (canvas) stays that of the chosen theme.
	ui.Effect(func() {
		k.Theme()
		el.Repaint()
	})
}
