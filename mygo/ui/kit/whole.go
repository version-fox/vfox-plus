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
	"math"

	"github.com/egoist/mygo/ui"
)

// Whole is v, a distance in dp by which something is moved on its way, on a whole number of device pixels of the window.
//
// Text that slides between pixels is rasterized again for each of four positions within a pixel on a desktop of Linux, the first
// time that it is drawn at each (https://github.com/egoist/mygo/issues/4943): in the frames of the motion that is allocations,
// and after it, glyphs that the cache of the window holds for nothing. On whole pixels a glyph keeps the position that it has at
// rest, so what moves rasterizes nothing of its own. It is for what slides a distance; a lift of a couple of dp would be two
// steps of it, and stays between pixels.
func (e *Env) Whole(v float32) float32 {
	if e.ctx == nil {
		return v
	}
	pixels := e.ctx.Scale().Peek() * e.ctx.Zoom()
	if pixels <= 0 {
		return v
	}
	return float32(math.Round(float64(v*pixels))) / pixels
}

// whole is what a value of a spring gives, on whole device pixels (Env.Whole), and nil for a nil value.
func (e *Env) whole(v *ui.Animated) func() float32 {
	if v == nil {
		return nil
	}
	return func() float32 { return e.Whole(v.Get()) }
}
