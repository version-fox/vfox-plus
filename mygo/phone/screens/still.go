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

import (
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// still reports whether nothing moves in the window: the theme says so, or the system asks for less motion, which the primitives of
// the kit (kit.Entrance, kit.Theme.Still) understand the same way. What moves by a motion of its own, as the check of a pairing, is
// not made where it is true, and what the motion would have ended with is there at once. It is read once, as a view is made.
func still(k kit.Ctx) bool { return stillIn(k, ui.Current()) }

// stillIn is still for the window that is given, which what runs later than a view is made (a read that ends) asks of the window
// that it was made in, as there is none current then.
func stillIn(k kit.Ctx, window *ui.Context) bool {
	return ui.Untrack(k.Theme).Still(ui.Untrack(window.Preferences).ReduceMotion)
}
