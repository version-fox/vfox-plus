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
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The numbers of the motion of the plugins are those of the web interface (mygo/web/src/toolchain-motion.ts), which does the same on the
// same springs: how far a row comes from the side, how small a mark is as it is stamped on, how long after the work the check is stamped
// on, and the edge of the fill of the wipe. The stagger and the rise are those of the kit's entrance (kit.Stagger*), which the web reads
// from motion.ts and the Go tests of the kit hold equal.
func TestTheNumbersOfTheMotionOfThePluginsAreTheWebInterfaces(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "toolchain-motion.ts"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]float64{}
	for _, match := range regexp.MustCompile(`(?m)^export const ([A-Z_]+) = (-?[0-9.]+);`).FindAllStringSubmatch(string(source), -1) {
		value, err := strconv.ParseFloat(match[2], 64)
		if err != nil {
			t.Fatalf("%s is no number: %v", match[1], err)
		}
		found[match[1]] = value
	}
	for name, want := range map[string]float64{
		"SIDE_FROM":    pages.SideFrom,
		"STAMP_FROM":   pages.StampFrom,
		"CHECK_WINDOW": float64(pages.CheckWindow / time.Millisecond),
		"WIPE_EDGE":    pages.WipeEdge,
	} {
		if got, ok := found[name]; !ok || math.Abs(got-want) > 1e-12 {
			t.Errorf("%s is %v in toolchain-motion.ts and %v in toolchain_motion.go", name, got, want)
		}
	}
	// The rise and the step are those of the web's entrance.
	motion, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "motion.ts"))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]float64{"STAGGER_RISE": kit.StaggerRise, "STAGGER_STEP": float64(kit.StaggerStep / time.Millisecond), "STAGGER_MAX": kit.StaggerMax} {
		match := regexp.MustCompile(`(?m)^export const ` + name + ` = (-?[0-9.]+);`).FindStringSubmatch(string(motion))
		if match == nil {
			t.Errorf("motion.ts has no %s", name)
			continue
		}
		if got, _ := strconv.ParseFloat(match[1], 64); math.Abs(got-want) > 1e-12 {
			t.Errorf("%s is %v in motion.ts and %v in the kit", name, got, want)
		}
	}
}
