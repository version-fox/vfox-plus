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
	"fmt"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// boxOutOfView is where a box that a scroll container holds out of view, the text in
// it and the text after it are once the box is scrolled into view, and how high what
// the container holds is.
type boxOutOfView struct {
	text, box, after ui.Rect
	extent           float32
}

func (b boxOutOfView) String() string {
	return fmt.Sprintf("text %v, box %v, after %v, extent %v", b.text, b.box, b.after, b.extent)
}

// layOutOutOfView makes, with scroll, a scroll container of 300 by 400 that holds, below
// 1000 DIP of room, a box that holds a box that holds a text, and a text after it, and
// scrolls the box into view. The text changes once, before the box has shown, where
// changed says so; else the container is made with the text that it changes to.
func layOutOutOfView(t *testing.T, scroll func() ui.Element, changed bool) boxOutOfView {
	t.Helper()
	const last = "Three words here\nand a second line"
	value := ui.NewSignal(last)
	if changed {
		value = ui.NewSignal("One")
	}
	var container, content, box, text, after ui.Element
	tt := ui.NewTester(func() {
		container = scroll().Style(s.Width(s.Fill), s.Height(s.Fill))
		container.Children(func() {
			content = ui.Column().Style(s.Align(s.Start), s.Padding(8))
			content.Children(func() {
				ui.Box().Style(s.Height(1000))
				ui.Column().Children(func() {
					box = ui.Row().Style(s.Padding(8))
					box.Children(func() { text = ui.Text(value.Get) })
				})
				after = ui.Text("after")
				ui.Box().Style(s.Height(500))
			})
		})
	}, 300, 400)
	t.Cleanup(tt.Close)
	tt.Frame()
	if changed {
		value.Set(last)
		tt.Frame()
	}
	// Nothing reads where the box is before it shows: a read would lay it out.
	container.ScrollTo(0, 900)
	tt.Frame()
	return boxOutOfView{text: text.Bounds(), box: box.Bounds(), after: after.Bounds(), extent: content.Bounds().H}
}

// A box that a scroll container holds out of view, whose text changes before it shows, is laid out as one made with that
// text once it shows. mygo before v1.0.0-beta.7 left such a box in its old size, the text wrapped in the old width and the
// box over what follows it (egoist/mygo#3112): the scroll containers of the kit and of the pages were a pose of it that
// laid out all that they held, until mygo laid the box out right.
func TestAScrollContainerLaysOutABoxChangedOutOfViewAsItIs(t *testing.T) {
	want := layOutOutOfView(t, ui.ScrollView, false)
	if got := layOutOutOfView(t, ui.ScrollView, true); got != want {
		t.Errorf("the box changed out of view shows %v, where one made with its text shows %v", got, want)
	}
}
