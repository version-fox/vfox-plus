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

package picture

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// NodeFinder is NodeAt for many points of one map: it arranges the crowded map of s once, as it is first shown in an
// element of w by h dp, and the function that it returns names the node that a point of the element is on. The tests
// that sweep the picture for a node ask it for thousands of points, and arranging a crowded map for each of them took
// more than twenty seconds.
func NodeFinder(s AtlasSpec, w, h float32) func(x, y float32) string {
	narrow := w < narrowPicture
	a := &atlas{spec: s, pitch: atlasPitch, narrow: narrow, text: 1, crowd: s.crowd(narrow, w, 1)}
	r := ui.Rect{W: w, H: h}
	return func(x, y float32) string { return a.nodeAt(x, y, r) }
}

// Cloud draws a cloud of the half length hx and the half breadth hy around (x, y) in the colour col, as the map draws the shadow of
// one, each of its discs a alpha strong in its middle.
func Cloud(p *ui.Painter, x, y, hx, hy float32, col style.Color, a float32) {
	newLife().cloud(p, point{x, y}, hx, hy, col, a)
}

// CloudsOfAMap draws the clouds that a map of two nodes has over its land, as the map draws them when its water is at full energy and
// has run for phase seconds, in the window of p that r is of, in the theme that dark says; a calm map (a crowded one on the processor) has
// none.
func CloudsOfAMap(p *ui.Painter, r ui.Rect, calm, dark bool, phase float64) {
	a := landOf(scene.Node{ID: "plugin:java"}, scene.Node{ID: "plugin:node"})
	a.reveal, a.calm = 1, calm
	l := newLife()
	l.e, l.phase = 1, phase
	l.lay(a)
	cs := kit.PaletteFor(settings.DefaultSeedColor, dark)
	l.clouds(p, a, a.view(r), &cs)
}
