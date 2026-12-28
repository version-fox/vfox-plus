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

import "github.com/egoist/mygo/ui"

// What the tests of the motion of the tiles read of a tile that the clock and the springs move.

// TileState is what the tile of a row has of its motion.
type TileState struct {
	// Swell and Drift are the breath: the ratio of the size, and the turn in degrees. X and Turn are the shake, in dp and in degrees.
	// Lean follows whether the row is touched, from 0 to 1.
	Swell, Drift, X, Turn, Lean float32
	// Energy and Phase are what the clock said in the last frame.
	Energy float32
	Phase  float64
	// Runs says that the loop of frames of the tile runs.
	Runs bool
}

// TileOf is the state of the tile of the row of the item with the ID, and whether it has one: a tile has none where nothing moves.
func (r *Rows) TileOf(id any) (TileState, bool) {
	h := r.hosts[id]
	if h == nil || h.life == nil {
		return TileState{}, false
	}
	l := h.life
	return TileState{
		Swell: l.swell.Peek(), Drift: l.drift.Peek(), X: l.x.Peek(), Turn: l.turn.Peek(), Lean: l.lean.Peek(),
		Energy: l.pulse.Energy, Phase: l.pulse.Phase, Runs: l.loop.Running(),
	}, true
}

// RowOf is where the row of the item with the ID is drawn, its pose among it, and where the layout has it, and whether the list
// has it.
func (r *Rows) RowOf(id any) (drawn, laid ui.Rect, ok bool) {
	h := r.hosts[id]
	if h == nil {
		return ui.Rect{}, ui.Rect{}, false
	}
	return h.wrap.Bounds(), h.wrap.LayoutBounds(), true
}
