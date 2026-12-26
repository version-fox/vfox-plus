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

// The command palette comes from the search button of the header and goes back into it: the kit's dialog grows from the control whose
// click opens it, on a window that a GPU draws, and fades where the processor draws, as the windows of these tests are drawn
// (kit.TestADialogAndAMenuScaleNothingAsTheyGrow and the tests of its pop keep the growth, which these tests cannot see). What the phone
// owes it is that it opens from the click of the button and leaves nothing awake once it has closed, which the frames that it asks for
// tell: a few in the first second, and none after the tail of the phone while it is shut. While it is open the field blinks its caret,
// two frames in a second, and nothing else is drawn.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// paletteName is the title of the palette, which shows while it is open.
const paletteName = "Command palette"

// drawnIn is how many frames the window draws while d goes by, which the window asks for.
func drawnIn(tt *ui.Tester, d time.Duration) int {
	before := tt.Stats().Frames
	tt.Advance(d)
	return tt.Stats().Frames - before
}

func TestThePaletteOpensFromTheSearchButtonAndRestsOnceItIsShut(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	root.App().SelectTab(app.TabOverview)
	tt := newTester(t, root, 360, 800)
	settle(tt)
	if got := drawnIn(tt, 2*time.Second); got != 0 {
		t.Fatalf("the tab that the phone rests on drew %d frames in 2 s", got)
	}
	if err := tt.Click("Search"); err != nil {
		t.Fatalf("the header has no search button: %v; the frame shows %q", err, tt.Texts())
	}
	if got := drawnIn(tt, time.Second); got < 8 || got > 62 {
		t.Errorf("the palette drew %d frames in the second that it opened in, want it to move (8 or more) and to settle (at most the 62 of a second)", got)
	}
	if !hasText(tt, paletteName) {
		t.Fatalf("the click did not open the palette; the frame shows %q", tt.Texts())
	}
	// The tail of the phone is over; the caret of the field that has the focus is all that the open palette draws.
	tt.Advance(kit.PhoneTail + time.Second)
	if got := drawnIn(tt, 2*time.Second); got > 6 {
		t.Errorf("the open palette drew %d frames in 2 s after the tail, more than the caret of its field blinking", got)
	}
	tt.Key(0, ui.KeyEscape)
	if got := drawnIn(tt, time.Second); got < 8 {
		t.Errorf("the palette drew %d frames in the second that it closed in, want it to go with a motion (8 or more)", got)
	}
	if hasText(tt, paletteName) {
		t.Fatalf("Escape left the palette open; the frame shows %q", tt.Texts())
	}
	tt.Advance(kit.PhoneTail + time.Second)
	if got := drawnIn(tt, 2*time.Second); got != 0 {
		t.Errorf("the window drew %d frames in 2 s after the palette had closed and the tail was over, want none", got)
	}
}
