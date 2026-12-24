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

// The navigation and the palette of the web interface move on the numbers of the kit (docs/en/dev/design-system.md#the-primitives-of-motion):
// the icon of the destination that opens starts from the same share of its size, and the results of the palette wait the same time for the panel
// that is still growing.
func TestTheNavigationAndThePaletteOfTheWebInterfaceHaveTheNumbersOfTheDesktops(t *testing.T) {
	for _, c := range []struct {
		file, name string
		want       float64
	}{
		{"nav-motion.ts", "NAV_BOUNCE_FROM", NavBounceFrom},
		{"palette-motion.ts", "RESULTS_AFTER", float64(PaletteResultsAfter / time.Millisecond)},
	} {
		source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", c.file))
		if err != nil {
			t.Fatal(err)
		}
		found := regexp.MustCompile(`(?m)^export const ` + c.name + ` = (-?[0-9.]+);`).FindSubmatch(source)
		if found == nil {
			t.Fatalf("%s has no number %s", c.file, c.name)
		}
		got, err := strconv.ParseFloat(string(found[1]), 64)
		if err != nil {
			t.Fatalf("%s of %s is no number: %v", c.name, c.file, err)
		}
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s is %v in %s and %v in the kit", c.name, got, c.file, c.want)
		}
	}
}
