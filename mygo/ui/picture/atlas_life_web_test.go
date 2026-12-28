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
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// The small detail of the map of the web interface (mygo/web/src/atlas-life.ts) is this one in another language, and the two are to show
// the same land, the same islands and the same motion: its numbers are these, and its kernel gives what the table of
// atlas_life_kernel_test.go says (atlas-life.test.ts holds it to the same table).
func TestTheLifeOfTheMapOfTheWebInterfaceHasTheNumbersOfTheDesktops(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "atlas-life.ts"))
	if err != nil {
		t.Fatal(err)
	}
	number := func(name string) float64 {
		t.Helper()
		found := regexp.MustCompile(`(?m)^export const ` + name + ` = ([0-9.]+);`).FindSubmatch(source)
		if found == nil {
			t.Fatalf("atlas-life.ts has no number %s", name)
		}
		value, err := strconv.ParseFloat(string(found[1]), 64)
		if err != nil {
			t.Fatalf("%s is no number: %v", name, err)
		}
		return value
	}
	for name, want := range map[string]float64{
		"LIFE_REACH": lifeReach, "LIFE_LEAN": lifeLean, "LIFE_BOB": lifeBob, "BOB_PERIOD": bobPeriod, "POP_LIFT": popLift,
		"LANTERN_RATE": lanternRate, "LANTERNS": lanterns, "GLINTS": glints, "GLINT_RATE": glintRate,
		"FLIES": flies, "CROWD_FLIES": crowdFlies, "SPECKS": specks, "CROWD_SPECKS": crowdSpecks, "TUFT_SWAY": tuftSway,
		"RIPPLES": ripples, "RING_SLOTS": ringSlots, "RING_SPAN": ringSpan, "RING_REACH": ringReach, "RING_OMEGA": ringOmega,
		"SHIVER_REACH": shiverReach, "CLOUD_SHADOWS": cloudShadows, "CLOUD_SHADE": cloudShade, "CLOUD_LIGHT": cloudLight,
		"CLOUD_TINT": cloudTint, "CLOUD_ROUND": cloudRound, "CLOUD_AWAKE": cloudAwake, "LIGHT_LAYERS": lightLayers, "LIGHT_REACH": lightReach,
	} {
		if got := number(name); math.Abs(got-want) > 1e-12 {
			t.Errorf("%s is %v in atlas-life.ts and %v in atlas_life.go", name, got, want)
		}
	}
	// The clouds are those of the shadows and the patch of light that follows them.
	if !regexp.MustCompile(`(?m)^export const CLOUD_COUNT = CLOUD_SHADOWS \+ 1;`).Match(source) {
		t.Error("the clouds of atlas-life.ts are not the shadows and one patch of light, as those of atlas_life.go are")
	}
	// The soft discs that a cloud is made of, one after the other, and how strong each is from its middle to its edge.
	table := func(name, fields string, count int) [][][]byte {
		t.Helper()
		block := regexp.MustCompile(`(?s)export const ` + name + ` = \[(.*?)\] as const;`).FindSubmatch(source)
		if block == nil {
			t.Fatalf("atlas-life.ts has no table %s", name)
		}
		rows := regexp.MustCompile(`\{ `+fields+` \},?`).FindAllSubmatch(block[1], -1)
		if len(rows) != count {
			t.Fatalf("%s of atlas-life.ts has %d rows, that of atlas_life.go has %d", name, len(rows), count)
		}
		return rows
	}
	same := func(name string, i int, found [][]byte, want ...float32) {
		t.Helper()
		for k, w := range want {
			got, err := strconv.ParseFloat(string(found[k+1]), 32)
			if err != nil || math.Abs(got-float64(w)) > 1e-6 {
				t.Errorf("row %d of %s has %s in atlas-life.ts, %v in atlas_life.go", i, name, found[k+1], w)
			}
		}
	}
	for i, found := range table("CLOUD_PUFFS", `x: (-?[0-9.]+), y: (-?[0-9.]+), r: ([0-9.]+)`, len(cloudPuffs)) {
		same("CLOUD_PUFFS", i, found, cloudPuffs[i].x, cloudPuffs[i].y, cloudPuffs[i].r)
	}
	for i, found := range table("CLOUD_FALLOFF", `at: ([0-9.]+), strength: ([0-9.]+)`, len(cloudFalloff)) {
		same("CLOUD_FALLOFF", i, found, cloudFalloff[i].at, cloudFalloff[i].strength)
	}
	// The land is laid out by series that are seeded by these names.
	for _, name := range []string{"atlas specks", "atlas flies", "atlas clouds"} {
		if !regexp.MustCompile(`stableHash\("` + name + `"\)`).Match(source) {
			t.Errorf("atlas-life.ts does not seed a series with the name %q", name)
		}
	}
}
