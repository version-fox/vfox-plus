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

//go:build e2e

package picture

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// FramesPrefix is what the description of a picture starts with in the build of the end-to-end scenarios, followed by the number
// of frames that the picture drew since it was made: "frames: 12". The scenarios read it from the automation tree
// (shared/tooling/internal/automation.Tree.Frames), to check that a picture at rest asks for no frame, and that one that is
// touched asks for them (docs/en/dev/design-system.md#awake-on-touch). The application says no such thing of its pictures.
const FramesPrefix = "frames: "

// frameCounter counts the frames that the picture on el draws, and tells the description of the element. The count reaches the
// description after the frame, in a function that the window runs (a frame of the picture does not write a signal), once for the
// frames that came in between: a picture that rests draws no frame, and so writes nothing and asks for nothing.
func frameCounter(el ui.Element) func() {
	c := ui.Current()
	frames, told, pending := 0, 0, false
	shown := ui.NewSignal(FramesPrefix + "0")
	el.Description(shown.Get)
	return func() {
		frames++
		if pending {
			return
		}
		pending = true
		c.Post(func() {
			pending = false
			if frames != told {
				told = frames
				shown.Set(FramesPrefix + strconv.Itoa(frames))
			}
		})
	}
}
