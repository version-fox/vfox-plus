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
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// The clock of the web interface (mygo/web/src/awake.ts) is this one in another language, and the pictures of the two must come to rest
// together and move as far: its numbers are these, as the springs of the web interface are those of kit.Expressive (webapp_design_test.go).
func TestTheClockOfTheWebInterfaceHasTheNumbersOfTheDesktopsClock(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "awake.ts"))
	if err != nil {
		t.Fatal(err)
	}
	number := func(name string) float64 {
		t.Helper()
		found := regexp.MustCompile(`(?m)^export const ` + name + ` = ([0-9.]+);|^const ` + name + ` = ([0-9.]+);`).FindSubmatch(source)
		if found == nil {
			t.Fatalf("awake.ts has no number %s", name)
		}
		text := string(found[1])
		if text == "" {
			text = string(found[2])
		}
		value, err := strconv.ParseFloat(text, 64)
		if err != nil {
			t.Fatalf("%s is no number: %v", name, err)
		}
		return value
	}
	millis := func(d time.Duration) float64 { return float64(d / time.Millisecond) }
	for name, want := range map[string]float64{
		"WEB_TAIL":       millis(WebTail),
		"ENTRANCE_BURST": millis(EntranceBurst),
		// The entrance of a region that names none, which the calm mark and the parts of a task have on the desktop, in the phone app
		// and in the web interface.
		"ENTRANCE_DEFAULT": millis(EntranceDefault),
		// The entrance of the web interface ends as the desktop's does: on the release that eases the energy to zero in the last of it,
		// and what touches a picture in the first frames of it is the window arriving.
		"ENTRANCE_RELEASE": millis(EntranceRelease),
		"ENTRANCE_ARRIVAL": millis(EntranceArrival),
		"GRACE":            millis(AwakeGrace),
		"AWAKE_RATE":       AwakeRate,
		"AWAKE_REST":       AwakeRest,
		"RELEASE_SETTLE":   releaseSettle,
		"MAX_PHASE_STEP":   maxPhaseStep,
	} {
		if got := number(name); math.Abs(got-want) > 1e-12 {
			t.Errorf("%s is %v in awake.ts and %v in awake.go", name, got, want)
		}
	}
	// The attack of the energy is the spring of the fast effects on both sides.
	if !regexp.MustCompile(`const ATTACK: Spring = SPRINGS\.fastEffects;`).Match(source) {
		t.Error("the attack of the clock of the web interface is not the spring of the fast effects, which the desktop's is")
	}
}
