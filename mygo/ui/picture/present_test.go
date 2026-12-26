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

// A picture takes the colours of the theme as it draws, so that it is drawn again in each frame of a flow of colours, which it follows, and it is
// drawn on an element that is given a theme of mygo's once for the theme that is chosen and not one for each of those frames.

import (
	"image"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// accented is the theme of the window with the accents of another seed, and its surfaces and layers as they are: what a flow to it changes in
// a picture is what the picture draws in an accent, and not what is under it.
func accented(from *kit.Theme, seed uint32) *kit.Theme {
	other := kit.NewTheme(seed, from.Dark, false, from.TextScale)
	to := *from
	cs, o := &to.Colors, other.Colors
	cs.Primary, cs.OnPrimary, cs.PrimaryContainer, cs.OnPrimaryContainer = o.Primary, o.OnPrimary, o.PrimaryContainer, o.OnPrimaryContainer
	cs.Secondary, cs.OnSecondary, cs.SecondaryContainer, cs.OnSecondaryContainer = o.Secondary, o.OnSecondary, o.SecondaryContainer, o.OnSecondaryContainer
	cs.Tertiary, cs.OnTertiary, cs.TertiaryContainer, cs.OnTertiaryContainer = o.Tertiary, o.OnTertiary, o.TertiaryContainer, o.OnTertiaryContainer
	return &to
}

// flowedPictures is a window with the two kinds of pictures, the conveyor and the map, both at rest.
func flowedPictures(t *testing.T) (*drawing, func()) {
	t.Helper()
	d := draw(t, 900, 700, false, false, func(k kit.Ctx) {
		mui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			picture.Activity(k, picture.ActivitySpec{ID: "activity", Pipeline: ended(), Description: "What vfox did"})
			picture.Atlas(k, picture.AtlasSpec{ID: "atlas", Map: resting(), Bands: [3]string{"Projects", "Versions", "Plugins"}, Global: "Global",
				Description: "Map of this computer"})
		})
	})
	return d, func() { d.advance(10 * time.Second) }
}

// changedPixels counts the pixels that are not the same in a and b, and of those, the ones that c has as a does.
func changedPixels(a, b, c image.Image) (changed, stale int) {
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 == r2 && g1 == g2 && b1 == b2 {
				continue
			}
			changed++
			if r3, g3, b3, _ := c.At(x, y).RGBA(); r3 == r1 && g3 == g1 && b3 == b1 {
				stale++
			}
		}
	}
	return changed, stale
}

// The pictures are drawn in each frame of a flow of colours, in the colours of that frame, on elements that are given no theme in any of them, and end as a window that took
// the theme at once does.
func TestThePicturesFollowTheColoursOfAFlowAndAreGivenNoThemeInEachFrameOfIt(t *testing.T) {
	const seed = 0xFF3F7D58
	drawings := picture.Drawings(t)
	d, rest := flowedPictures(t)
	rest()
	start := d.tester.Image()
	d.advance(500 * time.Millisecond)
	if n := differs(start, d.tester.Image()); n != 0 {
		t.Fatalf("the pictures are not at rest, %d pixels move", n)
	}

	// The window chooses the theme that it is in, as an application does as it makes its window: the first theme that is chosen is taken at once, and the next flows.
	d.env.SetTheme(d.env.Theme())
	d.env.SetTheme(accented(d.env.Theme(), seed))
	d.tester.Frame()
	d.tester.Frame()
	before := drawings.Load()
	sites := testsupport.Allocations(func() {
		for range 4 {
			d.tester.Frame()
		}
	})
	mid := d.tester.Image()
	if d.env.Theme() == d.env.Chosen() {
		t.Fatal("the flow was over before the frames that were looked at")
	}
	// Both pictures are drawn in each of the frames of the flow.
	if got := drawings.Load() - before; got < 2*4 {
		t.Errorf("the pictures were drawn %d times in the 4 frames of the flow, want each in each", got)
	}
	// And their elements are not given a theme in each of them: no theme of mygo's is made, nor the copy that the canvas of a picture makes.
	for site, n := range sites {
		if strings.Contains(site, "/ui/picture.canvas") || strings.Contains(site, "/ui/kit.(*Theme).UI") {
			t.Errorf("in 4 frames of a flow a theme of mygo's was made for the pictures: %d allocations at %s", n, site)
		}
	}

	d.advance(5 * time.Second)
	end := d.tester.Image()
	if d.env.Theme() != d.env.Chosen() {
		t.Fatal("the flow did not arrive")
	}
	changed, stale := changedPixels(start, end, mid)
	if changed < 500 {
		t.Fatalf("the accents changed %d pixels of the pictures, too few to see that they follow", changed)
	}
	if stale > changed/20 {
		t.Errorf("in the middle of the flow %d of the %d pixels of the pictures that the accents change are as before the flow: the pictures do not follow the colours", stale, changed)
	}

	// And the pictures end in the chosen colours: the picture is that of a window that took the theme at once, at the same time.
	other, otherRest := flowedPictures(t)
	otherRest()
	other.advance(500 * time.Millisecond)
	other.env.SetTheme(accented(other.env.Theme(), seed))
	other.advance(5 * time.Second)
	if n := differs(end, other.tester.Image()); n != 0 {
		t.Errorf("after the flow %d pixels of the pictures are not those of a window that took the theme at once", n)
	}
}
