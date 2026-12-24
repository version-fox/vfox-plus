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

package pages

import s "github.com/egoist/mygo/style"

// What the tests of the motion of the plugins read of the fill of a wipe.

// Inset is the clip that the paint asks for in each frame that the fill plays in.
func (w *Wipe) Inset() s.Inset { return w.inset() }

// Reveal puts the spring that opens the clip at a place, as far as 1 is the end of the button.
func (w *Wipe) Reveal(at float32) { w.reveal.Jump(at) }
