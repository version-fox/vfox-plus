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

package picture_test

// How the map looks (docs/en/dev/design-system.md#pictures): TestAtlasCapture writes the frames of its timeline to PNG files, to be looked
// at, when ATLAS_OUT names the directory, and does nothing without it:
//
//	cd mygo && ATLAS_OUT=/tmp/atlas go test ./ui/picture -run 'TestAtlasCapture$' -count=1
//
// ATLAS_ONLY=light-1280-run (a look, a width and a map: run, rest or crowd) writes one timeline; ATLAS_CROP=x0,y0,x1,y1 with ATLAS_ZOOM=3
// writes that part of each frame, enlarged without smoothing. The behaviours that the frames show are kept by atlas_life_test.go.

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

type atlasLook struct {
	name string
	dark bool
	seed uint32
}

var atlasLooks = []atlasLook{
	{"light", false, settings.DefaultSeedColor},
	{"dark", true, settings.DefaultSeedColor},
	{"tinted", false, 0xFF2E7D32},
}

func atlasWindow(t *testing.T, width, height float32, look atlasLook, build func(k kit.Ctx)) *drawing {
	t.Helper()
	table, err := assets.Files.ReadFile("icons.json")
	if err != nil {
		t.Fatal(err)
	}
	icons, err := fs.Sub(assets.Files, "icons")
	if err != nil {
		t.Fatal(err)
	}
	if err := kit.LoadIcons(table, icons); err != nil {
		t.Fatal(err)
	}
	env := kit.NewEnv(kit.NewTheme(look.seed, look.dark, false, 1))
	env.Reg.CollectText = true
	tester := mui.NewTesterWith(func() {
		env.Window(func() {
			k := kit.Ctx{Env: env}
			mui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface)).Children(func() { build(k) })
		})
	}, width, height, mui.TesterOptions{Preferences: mui.Preferences{TextScale: 1}})
	d := &drawing{t: t, env: env, tester: tester}
	t.Cleanup(d.close)
	tester.Frame()
	return d
}

func atlasElapse(d *drawing, span time.Duration) {
	const step, frame = 50 * time.Millisecond, 16 * time.Millisecond
	for ; span > 0; span -= step {
		d.tester.Advance(max(min(step, span)-frame, 0))
	}
}

func atlasBox(d *drawing, name string) mui.Rect {
	for _, n := range d.env.Reg.Snapshot(d.tester.Frame) {
		if n.Role == kit.RoleButton && n.Name == name {
			return n.Rect
		}
	}
	d.t.Fatalf("no picture named %q", name)
	return mui.Rect{}
}

func atlasSave(t *testing.T, dir, name string, img image.Image, box mui.Rect, width float32) {
	t.Helper()
	b := img.Bounds()
	scale := float32(b.Dx()) / width
	if scale <= 0 {
		scale = 1
	}
	r := image.Rect(max(int(box.X*scale)-4, 0), max(int(box.Y*scale)-4, 0), min(int((box.X+box.W)*scale)+4, b.Dx()), min(int((box.Y+box.H)*scale)+4, b.Dy()))
	type sub interface {
		SubImage(image.Rectangle) image.Image
	}
	cropped := img
	if si, ok := img.(sub); ok {
		cropped = si.SubImage(r)
	}
	// ATLAS_CROP="x0,y0,x1,y1" ATLAS_ZOOM=3 writes the part of the picture, enlarged without smoothing.
	if crop, zoom := os.Getenv("ATLAS_CROP"), os.Getenv("ATLAS_ZOOM"); crop != "" && zoom != "" {
		var x0, y0, x1, y1, k int
		if _, err := fmt.Sscanf(crop, "%d,%d,%d,%d", &x0, &y0, &x1, &y1); err != nil {
			t.Fatalf("ATLAS_CROP is x0,y0,x1,y1: %v", err)
		}
		if _, err := fmt.Sscanf(zoom, "%d", &k); err != nil || k < 1 {
			t.Fatalf("ATLAS_ZOOM is a whole number of times: %v", err)
		}
		base := cropped.Bounds().Min
		big := image.NewRGBA(image.Rect(0, 0, (x1-x0)*k, (y1-y0)*k))
		for y := 0; y < (y1-y0)*k; y++ {
			for x := 0; x < (x1-x0)*k; x++ {
				big.Set(x, y, cropped.At(base.X+x0+x/k, base.Y+y0+y/k))
			}
		}
		cropped = big
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, cropped); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The directory is the choice of whoever looks.
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o600); err != nil { //nolint:gosec // Likewise.
		t.Fatal(err)
	}
}

// TestAtlasCapture writes the frames of the map: at the entrance, in the middle of it, at rest, touched (the pointer over a node and
// over empty land), pressed, and after the tail; for the example map (installing and resting) and the crowded one, in each theme.
func TestAtlasCapture(t *testing.T) {
	out := os.Getenv("ATLAS_OUT")
	if out == "" {
		t.Skip("ATLAS_OUT names where the pictures go")
	}
	only := os.Getenv("ATLAS_ONLY")
	type shown struct {
		name string
		m    scene.Map
		node string
	}
	maps := []shown{
		{"run", exampleMap(), "plugin:java"},
		{"rest", resting(), "project:/home/me/storefront"},
		{"crowd", officialMap(), "plugin:java"},
	}
	for _, look := range atlasLooks {
		for _, width := range []float32{1280, 360} {
			if look.name == "tinted" && width != 1280 {
				continue
			}
			for _, one := range maps {
				name := look.name + "-" + strconv.Itoa(int(width)) + "-" + one.name
				if only != "" && only != name {
					continue
				}
				t.Run(name, func(t *testing.T) {
					spec := picture.AtlasSpec{ID: "atlas", Map: one.m, Bands: [3]string{"Projects", "Versions", "Plugins"}, Global: "Global",
						Description: "Map of this computer", OnOpen: func(scene.Node) {}}
					height := float32(2000)
					d := atlasWindow(t, width, height, look, func(k kit.Ctx) { picture.Atlas(k, spec) })
					box := atlasBox(d, spec.Description)
					save := func(point string) { atlasSave(t, out, name+"-"+point, d.tester.Image(), box, width) }
					atlasElapse(d, 100*time.Millisecond)
					save("a-entrance")
					atlasElapse(d, 500*time.Millisecond)
					save("b-mid")
					atlasElapse(d, 7*time.Second)
					save("c-rest")
					// The pointer over a node: the finder arranges a crowded map once, where the question for each point would again.
					var nx, ny float32
					found := false
					finder := picture.NodeFinder(spec, box.W, box.H)
					for y := box.Y + 4; y < box.Y+box.H && !found; y += 4 {
						for x := box.X + 4; x < box.X+box.W; x += 4 {
							if finder(x-box.X, y-box.Y) == one.node {
								nx, ny, found = x, y, true
								break
							}
						}
					}
					if !found {
						t.Fatalf("no point of the map is on %s", one.node)
					}
					d.tester.MoveTo(mui.Point{X: nx, Y: ny})
					atlasElapse(d, 300*time.Millisecond)
					save("d-node-300ms")
					atlasElapse(d, 900*time.Millisecond)
					save("e-node-1200ms")
					// The pointer over empty land, near the middle.
					d.tester.MoveTo(mui.Point{X: box.X + box.W*0.62, Y: box.Y + box.H*0.55})
					atlasElapse(d, 700*time.Millisecond)
					save("f-land")
					d.tester.Press(mui.Point{X: box.X + box.W*0.62, Y: box.Y + box.H*0.55}, 0)
					atlasElapse(d, 120*time.Millisecond)
					save("g-press")
					d.tester.Release(mui.Point{X: box.X + box.W*0.62, Y: box.Y + box.H*0.55})
					d.tester.MoveTo(mui.Point{X: -10, Y: -10})
					atlasElapse(d, 500*time.Millisecond)
					save("h-tail-500ms")
					atlasElapse(d, 8*time.Second)
					save("i-left")
				})
			}
		}
	}
}
