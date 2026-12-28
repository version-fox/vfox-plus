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

package automation

import (
	"strconv"
	"strings"
)

// framesPrefix is what the description of a picture starts with in the build of the end-to-end scenarios, followed by how many
// frames the picture drew since it was made: "frames: 12" (mygo/ui/picture.FramesPrefix, which the application of the releases
// does not say).
const framesPrefix = "frames: "

// Frames returns how many frames the node says that it drew, and whether it says so: the picture of the overview in the
// build of the end-to-end scenarios counts them, to let a scenario check that a picture at rest asks for no frame and that one
// that the pointer is over does (docs/en/dev/design-system.md#awake-on-touch).
func (n Node) Frames() (int, bool) {
	text, ok := strings.CutPrefix(n.Description, framesPrefix)
	if !ok {
		return 0, false
	}
	frames, err := strconv.Atoi(text)
	if err != nil || frames < 0 {
		return 0, false
	}
	return frames, true
}

// Frames returns how many frames the picture keyed key says that it drew: key is its key, or the key without the words that the
// application adds, such as the mode of the picture of the installations ("activity" for "activity conveyor"). False where the
// tree has no such picture, or where it counts none.
//
// A scenario that a picture at rest asks for no frame reads the count, waits as long as it likes, and reads it again: the
// counts are the same. One that the pointer wakes it moves the pointer over the picture and reads the count again: it has grown.
func (t Tree) Frames(key string) (int, bool) {
	node, ok := t.Find(func(n Node) bool {
		text := n.KeyText()
		_, counts := n.Frames()
		return counts && (text == key || strings.HasPrefix(text, key+" "))
	})
	if !ok {
		return 0, false
	}
	return node.Frames()
}
