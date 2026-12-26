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

package pages_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The title of a row of a tool whose version rolls is as wide as the plain title that says it whole: the label that holds the plugin and a space, and the version beside it,
// are together the width of `nodejs 22.11.0` set as one text. Then the row goes on a second line at the width at which the row of the plain title does, and the version starts
// where the plain title draws it. A room for the label that has a dp to spare, which a label that might be cut at the width of a rounding seems to ask for, makes the row a
// line higher than the plain row at one dp of each of the widths at which the title wraps, and draws the version a dp to the right of where the plain title has it. The
// sweep of kit's TestTheRollingTitleOfARowIsLaidOutAsThePlainTitleAtEveryWidth goes over those widths one dp at a time, with the title built as a row of a list builds it;
// this test holds the title that the pages build to the same width, which is what the sweep cannot see (it builds the title from the primitives of the kit, and not by
// rollingTitle).
//
// The test leaves a title to the font where the font does not set it whole as it sets its parts, the room of the plugin and a space and the places of the version, in which
// every digit is as wide as the widest: a font that kerns a pair of digits has a version that is not as wide as the plain title by what the font does, and not by the room.
func TestTheRollingTitleOfAToolIsAsWideAsThePlainTitle(t *testing.T) {
	style := kit.Type(kit.BodyLarge)
	for _, scale := range []float32{1, 1.5, 2} {
		for _, version := range []string{"21", "22.11.0", "22.21.0", "3.9.16", "24"} {
			t.Run(fmt.Sprintf("%v/%s", scale, version), func(t *testing.T) {
				setting := wideRow
				setting.scale = scale
				row := newToolRow(t, setting, versionOf(version), nil)
				k := kit.Ctx{Env: row.env}
				title := "nodejs " + version
				whole, _ := k.Measure(title, style, scale, 0)
				plugin, _ := k.Measure("nodejs", style, scale, 0)
				apart, _ := k.Measure("a a", style, scale, 0)
				joined, _ := k.Measure("aa", style, scale, 0)
				var widest, places float32
				for d := '0'; d <= '9'; d++ {
					width, _ := k.Measure(string(d), style, scale, 0)
					widest = max(widest, width)
				}
				for _, r := range version {
					if r >= '0' && r <= '9' {
						places += widest
						continue
					}
					width, _ := k.Measure(string(r), style, scale, 0)
					places += width
				}
				if expected := plugin + (apart - joined) + places; math.Abs(float64(whole-expected)) > 0.01 {
					t.Skipf("the font sets %q at %v %.3f dp wide whole and %.3f dp wide in its parts", title, scale, whole, expected)
				}
				label, ok := row.tt.Find(title)
				if !ok {
					t.Fatalf("the row says no title %q: %q", title, row.tt.Texts())
				}
				box, found := row.tt.Find(version)
				if !found {
					t.Fatalf("the version %q is not a text of its own: %q", version, row.tt.Texts())
				}
				if got := label.W + box.W; math.Abs(float64(got-whole)) > 0.01 {
					t.Errorf("the title %q is %.3f dp wide as the row builds it (the label %.3f and the version %.3f), and %.3f dp wide set whole", title, got, label.W, box.W, whole)
				}
			})
		}
	}
}
