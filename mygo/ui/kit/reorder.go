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
)

// The reorder of rows that change places (docs/en/dev/design-system.md#the-primitives-of-motion): a row that the layout moves, as
// another row comes or goes or the list is sorted again, does not jump to its new place but glides there on the default spatial
// spring. It is what is called FLIP: the layout puts the row where it ends, and what is drawn goes from where it was. The toolkit
// does it for the elements of a ui.For that it is asked to move (ui.Transition.Position), and the web interface with `flip` of
// mygo/web/src/motion.ts, which keeps where each row was.

// Reorder is the style of an element that glides to the place that the layout gives it, on the default spatial spring: a row of a
// list or a tile of a grid that is made by a ui.For with a key. Only the position moves, and no layer is made (a test of the kit
// counts them), as the transitions of the toolkit that fade a view make. Where the theme moves nothing, or the desktop asks for
// less motion, the element is at its new place at once. ListGroup gives it to its rows when it is given ReorderRows.
func Reorder(k Ctx) s.Attr { return rowMotion(k.Env, listOptions{reorder: true}) }
