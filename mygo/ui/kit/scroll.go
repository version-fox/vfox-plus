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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ScrollView is mygo's scroll container, ui.ScrollView, which the caller chains and styles
// as that one (TrackScroll, Style, Children), and which lays out the whole of what it holds.
// Every scroll container of the kit and of the screens is made here.
//
// In mygo v1.0.0-beta.6, a box made out of view in a scroll container keeps an old size
// after what it holds changes: the layout leaves a box that lies more than 128 DIP out of
// view to be arranged when it shows, and when something two boxes deep in it changes
// before then, the box keeps the size that it had. Scrolled into view, its text wraps in
// the old width and runs out of it, the box grows over what follows it, which stays where
// the old size put it, and the extent of the container is short. It is reported as
// egoist/mygo#3112, and mygo's main branch lays the box out right since egoist/mygo#3088,
// in no release yet.
//
// A pose of the container, here a scale of 1, has mygo lay out all that it holds, out of
// view too. In a list of 300 rows, the first frame arranges 603 nodes where it arranged
// 33, and measures the same 1,201; 20 small scrolls paint 105 nodes where they painted 93.
// The pixels are the same.
//
// The pose goes, and ScrollView is ui.ScrollView again, once a release of mygo lays the box
// out right, which TestMygoStillLeavesABoxChangedOutOfViewStale says by failing, or once
// egoist/mygo#3112 is closed as fixed in a release.
func ScrollView() ui.Element {
	return ui.ScrollView().Style(s.Scale(1))
}
