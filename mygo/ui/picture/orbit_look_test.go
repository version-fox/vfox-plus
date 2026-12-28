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

// What the orbit looks like (docs/en/dev/design-system.md#the-orbit), held by numbers where numbers can hold it: that the name under
// the ring stays legible, that the sides of a wide picture are sky and the sky at rest is more than a ring, that a light sky has
// light stars, and that the tasks that wait are not hidden behind the beads. The contact sheets (orbit_sheet_test.go) are for the eyes.

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// orbitLuminance is the relative luminance of a colour.
func orbitLuminance(r, g, b uint8) float64 {
	lin := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// orbitThemes are the themes of the checks: the light one and the dark one of the application, and a tinted one.
var orbitThemes = []struct {
	name string
	dark bool
	seed string
}{{"light", false, "orange"}, {"dark", true, "orange"}, {"tinted", false, "green"}}

// What is written under the ring stays legible in each theme and at each width: the light and the dust of the orbit are not behind it.
func TestTheNameUnderTheOrbitStaysLegible(t *testing.T) {
	for _, theme := range orbitThemes {
		for _, size := range orbitSizes {
			for _, name := range []string{"running", "done", "failed"} {
				t.Run(theme.name+" "+size.name+" "+name, func(t *testing.T) {
					pipeline := orbitState(t, name)
					d := orbitWindow(t, size.width, size.height, theme.dark, orbitSeeds[theme.seed], func(k kit.Ctx) { picture.Activity(k, orbitSpec(pipeline)) })
					d.tester.MoveTo(size.near)
					d.elapse(1500 * time.Millisecond)
					img := d.tester.Image()
					// The name is at the middle, in the last 34 dp, but for the room under it.
					band := image.Rect(int(size.width/2)-80, int(size.height)-34, int(size.width/2)+80, int(size.height)-8)
					var lights []float64
					for y := band.Min.Y; y < band.Max.Y; y++ {
						for x := band.Min.X; x < band.Max.X; x++ {
							c := img.RGBAAt(x, y)
							lights = append(lights, orbitLuminance(c.R, c.G, c.B))
						}
					}
					sorted := slices.Clone(lights)
					slices.Sort(sorted)
					ground := sorted[len(sorted)/2]
					ink := ground
					for _, light := range lights {
						if math.Abs(light-ground) > math.Abs(ink-ground) {
							ink = light
						}
					}
					hi, lo := math.Max(ink, ground), math.Min(ink, ground)
					if contrast := (hi + 0.05) / (lo + 0.05); contrast < 4.5 {
						t.Errorf("the name has a contrast of %.2f with what is behind it, under the 4.5 of text", contrast)
					}
				})
			}
		}
	}
}

// The sides of a wide picture are sky too: the clouds, the stars, the dust and the rings of the sky spread across it, so that the
// ring of 108 dp is not alone in a picture of 1280. The share of the pixels of the two sides that differ from the ground is a number
// of its own, and the picture of a phone has the sky as far as its edge.
func TestTheSidesOfAWidePictureAreSkyToo(t *testing.T) {
	for _, theme := range orbitThemes {
		t.Run(theme.name, func(t *testing.T) {
			d := orbitWindow(t, 1280, 300, theme.dark, orbitSeeds[theme.seed], orbitBuild(orbitState(t, "idle")))
			d.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
			img := d.tester.Image()
			// The ground is what most of the pixels of the side are.
			deviating, total := 0, 0
			for _, side := range []image.Rectangle{image.Rect(0, 0, 330, 270), image.Rect(950, 30, 1280, 270)} {
				var lights []float64
				for y := side.Min.Y; y < side.Max.Y; y++ {
					for x := side.Min.X; x < side.Max.X; x++ {
						c := img.RGBAAt(x, y)
						lights = append(lights, orbitLuminance(c.R, c.G, c.B))
					}
				}
				sorted := slices.Clone(lights)
				slices.Sort(sorted)
				ground := sorted[len(sorted)/2]
				for _, light := range lights {
					total++
					if math.Abs(light-ground) > 0.012*(ground+0.05) {
						deviating++
					}
				}
			}
			share := float64(deviating) / float64(total)
			t.Logf("%d of %d pixels of the sides (%.1f%%) are not the ground", deviating, total, 100*share)
			if share < 0.2 {
				t.Errorf("only %.1f%% of the pixels at the sides of a wide picture are sky, which the clouds, the stars, the dust, the rings and the moons spread across it", 100*share)
			}
		})
	}
}

// The picture at rest is more than a ring: leaving out any of the kinds of detail of its still composition changes it, whatever
// the theme. What moves on its own is not in it, and the picture that is still is the same whatever touched it
// (TestTheOrbitAtRestIsTheSameWhateverTouchedItAndWhere).
func TestThePictureAtRestIsMoreThanARing(t *testing.T) {
	shoot := func(name string, dark bool) *image.RGBA {
		d := orbitWindow(t, 1280, 300, dark, orbitSeeds["orange"], orbitBuild(orbitState(t, name)))
		d.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
		return d.tester.Image()
	}
	still := map[string]string{
		"nebula": "idle", "clouds": "idle", "stars": "idle", "dust": "idle", "rings": "idle", "moons": "idle", "beads": "idle", "seed": "idle",
		"echoes": "done", "scope": "done", "traveller": "done", "satellites": "queued", "track": "queued",
	}
	for _, dark := range []bool{false, true} {
		for _, kind := range picture.OrbitKinds {
			name, ok := still[kind]
			if !ok {
				continue
			}
			picture.OrbitRestore()
			with := shoot(name, dark)
			picture.OrbitLeaveOut(t, kind)
			without := shoot(name, dark)
			picture.OrbitRestore()
			sum, pixels := orbitDiff(with, without, orbitWhole, 0)
			t.Logf("dark=%v: %s adds %d (%d pixels) to the picture at rest", dark, kind, sum, pixels)
			if sum < 800 || pixels < 40 {
				t.Errorf("dark=%v: %s adds only %d (%d pixels) to the picture at rest", dark, kind, sum, pixels)
			}
		}
	}
}

// The nearest stars of a light sky are lights, not dust: each has a white core in a halo of the colour of its tone, which reads over a
// light ground where a dot of the colour alone does not.
func TestTheStarsOfALightSkyHaveWhiteCores(t *testing.T) {
	d := orbitWindow(t, 360, 260, false, orbitSeeds["orange"], orbitBuild(orbitState(t, "idle")))
	d.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
	img := d.tester.Image()
	// The picture is 360 by 260 dp; the stars are placed over its width and over the height above the name.
	bottom := 32.0
	top, height := 8.0, 260-bottom-16
	found := 0
	nearest := 0
	for i := range picture.OrbitStarCount() {
		row := picture.OrbitStarRow(i)
		if int(row[4]) != 2 {
			continue
		}
		nearest++
		x, y := int(row[0]*360), int(top+row[1]*height)
		if x < 4 || x > 355 || y < 4 || y > 255 {
			continue
		}
		// The core is a few pixels across: the whitest pixel of the middle of the star is near white.
		var core uint8
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				c := img.RGBAAt(x+dx, y+dy)
				core = max(core, min(c.R, min(c.G, c.B)))
			}
		}
		if core >= 238 {
			found++
		}
	}
	t.Logf("%d of the %d nearest stars have a white core", found, nearest)
	if found < nearest/2 {
		t.Errorf("only %d of the %d nearest stars of a light sky have a white core", found, nearest)
	}
}

// The tasks that wait are not hidden behind the beads of the ring: each satellite of the queue adds what its own size says to the
// picture, at the width of a computer and of a phone.
func TestTheTasksThatWaitAreNotHiddenBehindTheBeads(t *testing.T) {
	queue := func(n int) scene.Pipeline {
		var tasks []scene.Parcel
		for i, sdk := range []string{"nodejs", "python", "golang", "ruby", "maven"} {
			tasks = append(tasks, orbitUse(10+i, "use", sdk, "1.0", scene.ScopeGlobal, scene.StatusQueued))
		}
		return scene.Pipeline{Queue: tasks[:n+1]}
	}
	for _, size := range orbitSizes {
		for _, theme := range orbitThemes {
			t.Run(size.name+" "+theme.name, func(t *testing.T) {
				var added []int
				for n := 1; n <= 4; n++ {
					shoot := func() *image.RGBA {
						d := orbitWindow(t, size.width, size.height, theme.dark, orbitSeeds[theme.seed], orbitBuild(queue(n)))
						d.elapse(kit.EntranceBurst + 2*kit.DesktopTail)
						return d.tester.Image()
					}
					picture.OrbitRestore()
					with := shoot()
					picture.OrbitLeaveOut(t, "satellites")
					without := shoot()
					picture.OrbitRestore()
					_, pixels := orbitDiff(with, without, image.Rect(0, 0, int(size.width), int(size.height)), 10)
					added = append(added, pixels)
				}
				t.Logf("pixels that the satellites add, for 1 to 4 of them: %v", added)
				for n, pixels := range added {
					if pixels < 150*(n+1) {
						t.Errorf("%d satellites add only %d pixels to the picture: some are hidden", n+1, pixels)
					}
				}
			})
		}
	}
}
