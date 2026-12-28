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

// The surfaces of the web interface (mygo/web/src/surfaces.ts, theme.css) are those of the kit in another language, and a dialog,
// a switch or a snack bar must be as large and as far, and move as long, on both: its numbers are the consts of surfaces.go, and
// its springs are those of kit.Expressive (webapp_design_test.go holds the rest of them).
func TestTheSurfacesOfTheWebInterfaceHaveTheNumbersOfTheDesktops(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "surfaces.ts"))
	if err != nil {
		t.Fatal(err)
	}
	number := func(name string) float64 {
		t.Helper()
		found := regexp.MustCompile(`(?m)^export const ` + name + ` = (-?[0-9.]+);`).FindSubmatch(source)
		if found == nil {
			t.Fatalf("surfaces.ts has no number %s", name)
		}
		value, err := strconv.ParseFloat(string(found[1]), 64)
		if err != nil {
			t.Fatalf("%s is no number: %v", name, err)
		}
		return value
	}
	millis := func(d time.Duration) float64 { return float64(d / time.Millisecond) }
	for name, want := range map[string]float64{
		"DIALOG_FROM":        DialogFrom,
		"MENU_FROM":          MenuFrom,
		"CONTAIN_FROM_LEAST": ContainFromLeast,
		"CONTAIN_FROM_MOST":  ContainFromMost,
		// The springs that a dialog and a menu fade on: slow effects and default effects.
		"DIALOG_FADE_DAMPING":   Expressive.SlowEffects.Damping,
		"DIALOG_FADE_STIFFNESS": Expressive.SlowEffects.Stiffness,
		"MENU_FADE_DAMPING":     Expressive.DefaultEffects.Damping,
		"MENU_FADE_STIFFNESS":   Expressive.DefaultEffects.Stiffness,
		"SWITCH_THUMB_OFF":      SwitchThumbOff,
		"SWITCH_THUMB_ON":       SwitchThumbOn,
		"SWITCH_THUMB_PRESSED":  SwitchThumbPressed,
		"SWITCH_STRETCH":        SwitchStretch,
		"SWITCH_CHECK_FROM":     SwitchCheckFrom,
		"SWITCH_CHECK_TURN":     SwitchCheckTurn,
		"OUTLINE_OVERSHOOT":     OutlineOvershoot,
		"LOADING_ENTRANCE":      LoadingEntrance,
		"HOVER_BREATH":          HoverBreath,
		"RIPPLE_ALPHA":          RippleAlpha,
		"SNACK_RISE":            SnackRise,
		"PULSE_SCALE":           PulseScale,
		"PULSE_ROW_SCALE":       PulseRowScale,
		"PULSE_DELAY":           millis(PulseDelay),
		"PULSE_HOLD":            millis(PulseHold),
		"FOCUS_RING_WIDTH":      focusRingWidth,
		"FOCUS_RING_OFFSET":     focusRingOffset,
		"GLOW_RADIUS":           glowRadius,
		"GLOW_STRENGTH":         glowStrength,
		"AVATAR_ENTRANCE":       millis(AvatarEntrance),
	} {
		if got := number(name); math.Abs(got-want) > 1e-9 {
			t.Errorf("%s is %v in surfaces.ts and %v in surfaces.go", name, got, want)
		}
	}
}
