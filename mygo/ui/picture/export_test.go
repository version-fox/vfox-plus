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
	"fmt"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// Maskless has the pictures drawn without large masks, as on a phone or a GPU,
// until the test ends.
func Maskless(t testing.TB) {
	saved := maskless
	maskless = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { maskless = saved })
}

// TurnedShapes counts the shapes that the pictures draw transformed, which cost the
// processor many times as much as those that stand, until the test ends.
func TurnedShapes(t testing.TB) *atomic.Int64 {
	var count atomic.Int64
	saved := turnedHook
	turnedHook = func() {
		count.Add(1)
		if saved != nil {
			saved()
		}
	}
	t.Cleanup(func() { turnedHook = saved })
	return &count
}

// Paintings counts the paintings of the maps, one for each frame that draws one, until the test ends.
func Paintings(t testing.TB) *atomic.Int64 {
	var count atomic.Int64
	saved := painted
	painted = func() {
		count.Add(1)
		saved()
	}
	t.Cleanup(func() { painted = saved })
	return &count
}

// Drawings counts the frames that the pictures draw, one for each frame that draws one, until the test ends.
func Drawings(t testing.TB) *atomic.Int64 {
	var count atomic.Int64
	saved := drawing
	drawing = func() func() {
		count.Add(1)
		return saved()
	}
	t.Cleanup(func() { drawing = saved })
	return &count
}

// TimedDrawings lists how long each frame that a picture draws took to draw, in the order of the frames, until the test ends.
// The list is read once no window draws.
func TimedDrawings(t testing.TB) func() []time.Duration {
	var (
		mu    sync.Mutex
		times []time.Duration
	)
	saved := drawing
	drawing = func() func() {
		ended := saved()
		start := time.Now()
		return func() {
			ended()
			mu.Lock()
			times = append(times, time.Since(start))
			mu.Unlock()
		}
	}
	t.Cleanup(func() { drawing = saved })
	return func() []time.Duration {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(times)
	}
}

// AllocatedDrawings lists how many objects each frame that a picture draws allocated while it drew, in the order of the frames,
// until the test ends. It reads the memory statistics around each frame, which stops the world: the frames are not timed.
//
// The collector is off meanwhile: a collection empties the pools that the toolkit and the runtime draw with, and the frame after
// it makes their objects anew, up to 15 over what the picture makes of a frame, whenever the collection happens to come.
func AllocatedDrawings(t testing.TB) func() []uint64 {
	percent := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(percent) })
	var (
		mu     sync.Mutex
		counts []uint64
	)
	saved := drawing
	drawing = func() func() {
		ended := saved()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)
		return func() {
			var after runtime.MemStats
			runtime.ReadMemStats(&after)
			ended()
			mu.Lock()
			counts = append(counts, after.Mallocs-before.Mallocs)
			mu.Unlock()
		}
	}
	t.Cleanup(func() { drawing = saved })
	return func() []uint64 {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(counts)
	}
}

// Segment draws a straight line of width w from (x0, y0) to (x1, y1).
func Segment(p *ui.Painter, x0, y0, x1, y1, w float32, col style.Color) {
	segment(p, point{x0, y0}, point{x1, y1}, w, col)
}

// Banks draws the banks of a river of the map that runs straight from (x0, y) to
// (x1, y), half wide, from the part from of it to the part to, in dashes.
func Banks(p *ui.Painter, x0, x1, y, half, from, to, start, on, off, w float32, col style.Color) {
	var r water
	for i := range riverSteps + 1 {
		r.at[i] = point{x0 + (x1-x0)*float32(i)/riverSteps, y}
		r.normal[i] = point{0, 1}
		r.half[i] = half
	}
	r.length = x1 - x0
	r.banks(p, from, to, start, on, off, w, col)
}

// NodeAt is the node of the map that (x, y) of an element of w by h dp is on, as
// the map is first shown.
func NodeAt(s AtlasSpec, x, y, w, h float32) string {
	narrow := w < narrowPicture
	crowd := s.crowd(narrow, w, 1)
	a := &atlas{spec: s, pitch: atlasPitch, narrow: narrow, text: 1, crowd: crowd}
	return a.nodeAt(x, y, ui.Rect{W: w, H: h})
}

// ToolText draws the pill of a plugin of a crowded map with its text scaled by
// scale, and returns where the line of its name ends, where the pill starts and
// ends, and where the shape of the plugin of the row before it starts, all under
// the plugin.
func ToolText(p *ui.Painter, cs *kit.Palette, scale float32) (name, top, bottom, next float32) {
	a := &atlas{text: scale, crowd: &arrangement{}}
	at := point{100, 100}
	_, h := measure(p, ui.Span{Text: "gjpqy", Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(atlasCaption*scale), style.FontWeight(style.Weight(captionWeight)))})
	same := func(c style.Color) style.Color { return c }
	box := a.pill(p, cs, scene.StateReady, "1.2.3", a.pillAt(at), atlasCaption*scale, growth{tint: same, words: same, pill: same, k: 1, wide: 1})
	return a.nameAt(at).y + h/2 - at.y, box.Y - at.y, box.Y + box.H - at.y, crowdRow*scale - crowdSize/2
}

// CutVersions lists the plugins of the crowded map of s whose pills, as it is
// first shown in an element w dp wide of a narrow window or not, cut the versions
// that they say short, although they are as short as those that its columns leave
// room for.
func CutVersions(s AtlasSpec, narrow bool, w float32) []string {
	crowd := s.crowd(narrow, w, 1)
	a := &atlas{spec: s, pitch: atlasPitch, narrow: narrow, text: 1, crowd: crowd}
	runes := a.labelRunes(a.view(ui.Rect{W: w, H: crowd.height}))
	var cut []string
	for _, n := range a.spec.Map.Nodes {
		whole := toolVersion(n, atlasLabelRunes)
		if said := toolVersion(n, runes[n.ID]); n.Kind == scene.KindPlugin && utf8.RuneCountInString(whole) <= crowdWhole && said != whole {
			cut = append(cut, n.ID+": "+said+", not "+whole)
		}
	}
	return cut
}

// Collisions lists the shapes, names and pills of the nodes of the crowded map of
// s that meet those of another node or leave the picture, as the map is first
// shown in an element w dp wide, of a narrow window or not, with its text scaled
// by scale.
func Collisions(p *ui.Painter, s AtlasSpec, narrow bool, w, scale float32) []string {
	crowd := s.crowd(narrow, w, scale)
	a := &atlas{spec: s, pitch: atlasPitch, narrow: narrow, text: scale, crowd: crowd}
	cam := a.view(ui.Rect{W: w, H: crowd.height})
	runes := a.labelRunes(cam)
	type part struct {
		id, what string
		box      ui.Rect
	}
	var parts []part
	measure := func(text string, weight int) (float32, float32) {
		return measure(p, ui.Span{Text: text, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(atlasCaption*scale), style.FontWeight(style.Weight(weight)))})
	}
	for _, n := range a.spec.Map.Nodes {
		at := a.place(cam, n)
		if n.Kind != scene.KindPlugin {
			w, h := measure(shorten(a.name(n), runes[n.ID]), captionWeight)
			parts = append(parts, part{n.ID, "shape", square(at, nodeSize)},
				part{n.ID, "name", captionBox(w, h, at.x, at.y+nodeSize*0.62+8*scale)})
			continue
		}
		parts = append(parts, part{n.ID, "shape", square(at, crowdSize)})
		name := a.nameAt(at)
		nw, nh := measure(shorten(n.Label, runes[n.ID]), captionWeight)
		parts = append(parts, part{n.ID, "name", captionBox(nw, nh, name.x, name.y)})
		if text := toolVersion(n, runes[n.ID]); text != "" {
			pw, ph := measure(text, pillWeight)
			parts = append(parts, part{n.ID, "pill", a.pillBox(pw, ph, a.pillAt(at))})
		}
	}
	// A dp over the edge of another is not seen.
	meet := func(x, y ui.Rect) bool {
		return min(x.X+x.W, y.X+y.W)-max(x.X, y.X) > 1 && min(x.Y+x.H, y.Y+y.H)-max(x.Y, y.Y) > 1
	}
	var found []string
	for i, x := range parts {
		if x.box.X < -1 || x.box.X+x.box.W > w+1 || x.box.Y < -1 || x.box.Y+x.box.H > crowd.height+1 {
			found = append(found, fmt.Sprintf("the %s of %s leaves the picture: %v", x.what, x.id, x.box))
		}
		for _, y := range parts[i+1:] {
			if x.id != y.id && meet(x.box, y.box) {
				found = append(found, fmt.Sprintf("the %s of %s meets the %s of %s", x.what, x.id, y.what, y.id))
			}
		}
	}
	return found
}

// Rivers are how wide at its widest each river of the map of s shows, in dp, as the
// map is first shown in an element of w by h dp (h 0: as high as a crowded map asks to
// be), whether it rests, as the rivers of a crowded map do, and how large a node is.
func Rivers(s AtlasSpec, w, h float32) (widest []float32, resting []bool, node float32) {
	narrow := w < narrowPicture
	crowd := s.crowd(narrow, w, 1)
	node = nodeSize
	if crowd != nil {
		node = crowdSize
		if h == 0 {
			h = crowd.height
		}
	}
	a := &atlas{spec: s, pitch: atlasPitch, narrow: narrow, text: 1, crowd: crowd, reveal: 1, nodes: map[string]scene.Node{}, looks: map[string]look{}}
	for _, n := range s.Map.Nodes {
		a.nodes[n.ID] = n
	}
	cs := kit.NewTheme(settings.DefaultSeedColor, false, false, 1).Colors
	for _, river := range a.streams(a.view(ui.Rect{W: w, H: h}), &cs, cs.Surface) {
		top := float32(0)
		for _, half := range river.water.half {
			top = max(top, 2*half)
		}
		widest = append(widest, top)
		resting = append(resting, river.quiet)
	}
	return widest, resting, node
}

// Ribbon draws the water of a river that runs straight from (x0, y) to (x1, y), end wide
// at its ends and middle wide in its middle.
func Ribbon(p *ui.Painter, x0, x1, y, end, middle float32, col style.Color) {
	var w water
	for i := range riverSteps + 1 {
		t := float32(i) / riverSteps
		off := 2*t - 1
		w.at[i] = point{x0 + (x1-x0)*t, y}
		w.normal[i] = point{0, 1}
		w.half[i] = (middle + (end-middle)*off*off) / 2
	}
	w.length = x1 - x0
	w.ribbon(p, 1, 0, func(float32) style.Color { return col })
}

// Pool draws the pool of a map, an ellipse of the ground of the radii rx and rz, around the middle of the
// window of the painter, in the view that yaw and pitch give, with the shapes of a map that turns on the
// processor if light is set.
func Pool(p *ui.Painter, light bool, yaw, pitch float64, scale, cx, cy float32, rx, rz float64, col style.Color) {
	c := newCamera(yaw, pitch, scale)
	c.cx, c.cy, c.light = cx, cy, light
	c.pool(p, 0, 0, rx, rz, col)
}

// PillSpan is the text of the pill of a version of a node, at the scale of text.
func PillSpan(text string, scale float32) ui.Span {
	return ui.Span{Text: text, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(atlasCaption*scale), style.FontWeight(style.Weight(pillWeight)))}
}

// Pill paints the pill of a version of a node that is in use, centred at (x, y), at the scale of text, and returns its
// box and the top left corner of its text as the pill measures it.
func Pill(p *ui.Painter, cs *kit.Palette, text string, x, y, scale float32) (box ui.Rect, textX, textY float32) {
	a := &atlas{text: scale, crowd: &arrangement{}}
	same := func(c style.Color) style.Color { return c }
	box = a.pill(p, cs, scene.StateReady, text, point{x, y}, atlasCaption*scale, growth{tint: same, words: same, pill: same, k: 1, wide: 1})
	w, h := measure(p, PillSpan(text, scale))
	return box, x - w/2, y - h/2
}
