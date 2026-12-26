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

// The locks of the web interface (mygo/web/src/locks-*.ts) are these in another language, and the desktop, the phone and the web
// interface show one scene: what is where, how big it is, how fast it moves and how far a touch pushes it are the same numbers on
// each. Nothing here runs the TypeScript; it reads it, and holds each function of the one to the numbers of the function of the
// other, which a mistyped 0.21 for 0.12 is not.

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// lockSource is the text of the files of the web interface that it names.
func lockSource(t *testing.T, names ...string) string {
	t.Helper()
	var all strings.Builder
	for _, name := range names {
		text, err := os.ReadFile(filepath.Join("..", "..", "web", "src", name)) //nolint:gosec // A source of the web interface, which the caller names.
		if err != nil {
			t.Fatal(err)
		}
		all.Write(text)
		all.WriteByte('\n')
	}
	return all.String()
}

// lockWebFiles are the files of the web interface that the locks are in: the scene and the state, the cycle of the work, the gates,
// the world, the water, the boats and the frame that draws them in order.
var lockWebFiles = []string{
	"locks-scene.ts", "locks-cycle.ts", "locks-gate.ts", "locks-world.ts", "locks-water.ts", "locks-boat.ts", "locks-draw.ts",
}

// lockGoSource is the text of the files of the locks of the desktop.
func lockGoSource(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	for _, name := range []string{
		"locks.go", "locks_state.go", "locks_cycle.go", "locks_gate.go", "locks_world.go", "locks_water.go", "locks_boat.go",
	} {
		text, err := os.ReadFile(name) //nolint:gosec // A source of the locks, from the list above.
		if err != nil {
			t.Fatal(err)
		}
		all.Write(text)
		all.WriteByte('\n')
	}
	return all.String()
}

var (
	lockComments = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	lockStrings  = regexp.MustCompile("\"(?:[^\"\\\\\\n]|\\\\.)*\"|`[^`]*`")
	lockNumbers  = regexp.MustCompile(`(?:^|[^\w.])((?:0[xX][0-9a-fA-F]+)|(?:\d+(?:\.\d+)?(?:[eE][-+]?\d+)?))`)
)

// lockBody is the body of the function name in source, which a Go method and a TypeScript function or method both have between
// braces after their parameters; "" if there is none. A line that begins with the name of a TypeScript function is its definition
// where the parameters are followed by a return type or by the body, and a call where they are followed by anything else.
func lockBody(source, name string, typescript bool) string {
	var start *regexp.Regexp
	if typescript {
		start = regexp.MustCompile(`(?m)^\s*(?:export\s+)?(?:private\s+)?(?:function\s+)?` + regexp.QuoteMeta(name) + `\s*\(`)
	} else {
		start = regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?` + regexp.QuoteMeta(name) + `\(`)
	}
	for _, found := range start.FindAllStringIndex(source, -1) {
		// The parameters end where their parentheses do; the body begins at the next brace.
		i, depth := found[1]-1, 0
		for ; i < len(source); i++ {
			switch source[i] {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 {
				break
			}
		}
		after := strings.TrimLeft(source[i+1:], " \t")
		if typescript && !strings.HasPrefix(after, "{") && !strings.HasPrefix(after, ":") {
			continue
		}
		open := strings.IndexByte(source[i:], '{')
		if open < 0 {
			return ""
		}
		i += open
		depth = 0
		for j := i; j < len(source); j++ {
			switch source[j] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return source[i+1 : j]
				}
			}
		}
	}
	return ""
}

// lockLiterals are the numbers that the text of a function writes, other than 0 and 1, which every function writes for its own
// reasons (the start of a loop, the whole of a fraction), sorted.
func lockLiterals(body string) []float64 {
	body = lockComments.ReplaceAllString(body, "")
	body = lockStrings.ReplaceAllString(body, `""`)
	var found []float64
	for _, m := range lockNumbers.FindAllStringSubmatch(body, -1) {
		text := m[1]
		var value float64
		if strings.HasPrefix(strings.ToLower(text), "0x") {
			n, err := strconv.ParseUint(text[2:], 16, 64)
			if err != nil {
				continue
			}
			value = float64(n)
		} else {
			v, err := strconv.ParseFloat(text, 64)
			if err != nil {
				continue
			}
			value = v
		}
		if value != 0 && value != 1 {
			found = append(found, value)
		}
	}
	slices.Sort(found)
	return found
}

// lockOnlyIn lists the numbers of a that b lacks, as a multiset difference.
func lockOnlyIn(a, b []float64) []float64 {
	rest := slices.Clone(b)
	var only []float64
	for _, v := range a {
		if i := slices.Index(rest, v); i >= 0 {
			rest = slices.Delete(rest, i, i+1)
		} else {
			only = append(only, v)
		}
	}
	return only
}

func lockSortedLiterals(values []float64) []float64 {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	if len(sorted) == 0 {
		return nil
	}
	return sorted
}

// Each function of the locks of the desktop writes the numbers that its twin of the web interface writes: where things stand, how
// big they are, how long and how far they move and how much they are pushed. The few numbers that only one of them writes are the
// ones that the languages need and the other leaves to its library (the rest of a spring, the room of a clock), and are listed.
func TestTheLocksOfTheWebInterfaceHaveTheNumbersOfTheDesktops(t *testing.T) {
	goSource := lockGoSource(t)
	webSource := lockSource(t, lockWebFiles...)
	pairs := []struct {
		goName, webName string
		// goOnly and webOnly are what one of them has that the other does not.
		goOnly, webOnly []float64
	}{
		// The scene, its state and its geometry.
		{"edge", "edge", nil, nil},
		{"lockGeometry", "geometry", nil, nil},
		{"sway", "sway", nil, nil},
		{"lockNoise", "noise", nil, nil},
		{"lockSmooth", "smooth", nil, nil},
		{"lockDot", "dot", nil, nil},
		// The desktop turns the clock into radians as it prepares; the web does it as the scene is made.
		{"prepare", "prepare", []float64{2}, nil},
		{"lockHue", "hue", nil, nil},
		// The desktop ranges over an array of three colours, whose length is a literal.
		{"lockCool", "cool", []float64{3}, nil},
		{"palette", "palette", nil, nil},
		{"story", "story", nil, nil},
		{"levels", "levels", nil, nil},
		{"touch", "touch", nil, nil},
		{"wispHome", "wispHome", nil, nil},
		{"reedAt", "reedAt", nil, nil},
		{"birdAt", "birdAt", nil, nil},
		{"lampAt", "lampAt", nil, nil},
		{"lights", "lights", nil, nil},
		{"words", "words", nil, nil},
		{"status", "status", nil, nil},
		// The desktop's span has the regular weight of its family; the web says it.
		{"failure", "failure", nil, []float64{400}},
		{"lockMiddle", "middle", nil, nil},
		// The desktop's clock is a time.Time, and the web's a number of milliseconds.
		{"begin", "begin", nil, []float64{1000}},
		{"ease", "ease", nil, []float64{0.001, 0.01}},
		{"kick", "kick", nil, nil},
		{"drop", "drop", nil, nil},
		// The cycle of the work and the boats that it puts in place.
		{"lockStep", "lockStep", nil, nil},
		{"cycle", "cycle", nil, nil},
		{"place", "place", nil, nil},
		{"fleet", "fleet", nil, nil},
		{"boatColour", "boatColour", nil, nil},
		// The gates, their towers and what stands on them.
		{"tower", "tower", nil, nil},
		{"gate", "gate", nil, nil},
		{"leak", "leak", nil, nil},
		{"lamps", "lamps", nil, nil},
		{"barrier", "barrier", nil, nil},
		{"culverts", "culverts", nil, nil},
		// The desktop's table of the places of the crates is an array, whose lengths are literals.
		{"crates", "crates", []float64{2, 5}, nil},
		// The world: the sky, the hills, the bank and the house, the walls, the flags, the plaque, the birds and the reeds.
		{"sky", "sky", nil, nil},
		{"ridge", "ridge", nil, nil},
		{"hills", "hills", nil, nil},
		{"bank", "bank", nil, nil},
		{"trees", "trees", nil, nil},
		{"houseScale", "houseScale", nil, nil},
		{"houseAt", "houseAt", nil, nil},
		{"house", "house", nil, nil},
		{"wall", "wall", nil, nil},
		{"ladder", "ladder", nil, nil},
		{"drips", "drips", nil, nil},
		{"mastAt", "mastAt", nil, nil},
		{"flags", "flags", nil, nil},
		{"plaque", "plaque", nil, nil},
		{"birds", "birds", nil, nil},
		{"ground", "ground", nil, nil},
		{"reeds", "reeds", nil, nil},
		{"wisp", "wisp", nil, nil},
		{"halo", "halo", nil, nil},
		// The water.
		{"pool", "pool", nil, nil},
		{"fish", "fish", nil, nil},
		{"lilies", "lilies", nil, nil},
		{"ducks", "ducks", nil, nil},
		{"foam", "foam", nil, nil},
		{"mirror", "mirror", nil, nil},
		{"ripples", "ripples", nil, nil},
		// The boats.
		{"vessels", "vessels", nil, nil},
		{"vessel", "vessel", nil, nil},
		{"moored", "moored", nil, nil},
	}
	for _, pair := range pairs {
		goBody := lockBody(goSource, pair.goName, false)
		webBody := lockBody(webSource, pair.webName, true)
		if goBody == "" || webBody == "" {
			t.Errorf("%s: no body found (desktop %t, web %t)", pair.goName, goBody != "", webBody != "")
			continue
		}
		desktop, web := lockLiterals(goBody), lockLiterals(webBody)
		if only := lockOnlyIn(desktop, web); !slices.Equal(only, lockSortedLiterals(pair.goOnly)) {
			t.Errorf("%s: the desktop has numbers that the web interface lacks: %v (allowed %v)", pair.goName, only, pair.goOnly)
		}
		if only := lockOnlyIn(web, desktop); !slices.Equal(only, lockSortedLiterals(pair.webOnly)) {
			t.Errorf("%s: the web interface has numbers that the desktop lacks: %v (allowed %v)", pair.goName, only, pair.webOnly)
		}
	}
}

// The constants of the locks are the same on both: the widths of what stands, the times, the counts and the numbers of the springs.
func TestTheConstantsOfTheLocksOfTheWebInterfaceAreTheDesktops(t *testing.T) {
	source := lockSource(t, "locks-scene.ts")
	number := func(name string) float64 {
		t.Helper()
		found := regexp.MustCompile(`(?m)^(?:export )?const ` + name + ` = ([0-9.]+);`).FindStringSubmatch(source)
		if found == nil {
			t.Fatalf("locks-scene.ts has no number %s", name)
		}
		value, err := strconv.ParseFloat(found[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	for name, want := range map[string]float64{
		"PIER":         lockPier,
		"LEAF":         lockLeaf,
		"MARGIN":       lockMargin,
		"MAX_N":        lockMaxN,
		"GATES":        lockGates,
		"BODIES":       lockBodies,
		"BOATS":        lockBoats,
		"NARROW":       lockNarrow,
		"HOP":          lockHop,
		"START":        lockStart,
		"LIFE":         lockLife,
		"CLUMPS":       lockClumps,
		"BIRDS":        lockBirds,
		"FISHES":       lockFishes,
		"DUCKS":        lockDucks,
		"LAMPS":        lockLamps,
		"DROPS":        lockDrops,
		"POSES":        lockPoses,
		"LABEL_ROOM":   labelRoom,
		"LONGEST_STEP": longestStep.Seconds(),
		"FIRST_STEP":   firstStep.Seconds(),
	} {
		if got := number(name); math.Abs(got-want) > 1e-12 {
			t.Errorf("%s is %v in locks-scene.ts and %v in the locks of the desktop", name, got, want)
		}
	}
	// The numbers of the springs, in the order that the desktop numbers them.
	table := regexp.MustCompile(`(?s)export const LK = \{(.*?)\} as const;`).FindStringSubmatch(source)
	if table == nil {
		t.Fatal("locks-scene.ts has no LK")
	}
	have := map[string]int{}
	for _, m := range regexp.MustCompile(`(\w+):\s*(\d+)`).FindAllStringSubmatch(table[1], -1) {
		have[m[1]], _ = strconv.Atoi(m[2])
	}
	want := map[string]int{
		"run": lkRun, "done": lkDone, "fail": lkFail, "halt": lkHalt, "queue": lkQueue, "flag": lkFlag, "fill": lkFill, "open": lkOpen,
		"swell": lkSwell, "reed": lkReed, "bird": lkBird, "fish": lkFish, "duck": lkDuck, "knock": lkKnock, "lamp": lkLamp,
		"lift": lkLift, "heel": lkHeel, "sag": lkSag, "sign": lkSign, "house": lkHouse, "parX": lkParX, "parY": lkParY,
		"wispX": lkWispX, "wispY": lkWispY, "glow": lkGlow, "glowX": lkGlowX, "glowY": lkGlowY, "count": lkCount,
	}
	for name, number := range want {
		if got, ok := have[name]; !ok || got != number {
			t.Errorf("the spring %s is %d in locks-scene.ts and %d in the locks of the desktop", name, got, number)
		}
	}
	if len(have) != len(want) {
		t.Errorf("LK has %d springs in locks-scene.ts and the desktop has %d", len(have), len(want))
	}
	// The bands of the sky.
	bands := regexp.MustCompile(`export const SKY = \[([^\]]*)\]`).FindStringSubmatch(source)
	if bands == nil {
		t.Fatal("locks-scene.ts has no SKY")
	}
	var web []float64
	for _, text := range strings.Split(bands[1], ",") {
		if v, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
			web = append(web, v)
		}
	}
	if len(web) != len(lockSky) {
		t.Fatalf("SKY has %d bands in locks-scene.ts and %d on the desktop", len(web), len(lockSky))
	}
	for i, v := range lockSky {
		if math.Abs(web[i]-float64(v)) > 1e-6 {
			t.Errorf("band %d of the sky is %v in locks-scene.ts and %v on the desktop", i, web[i], v)
		}
	}
}

// The kinds of small detail are the same on both, in the order of their bits, which the tests that leave them out one at a time
// number.
func TestTheKindsOfDetailOfTheLocksOfTheWebInterfaceAreTheDesktops(t *testing.T) {
	source := lockSource(t, "locks-scene.ts")
	list := regexp.MustCompile(`(?s)export const KINDS = \[(.*?)\] as const;`).FindStringSubmatch(source)
	if list == nil {
		t.Fatal("locks-scene.ts has no KINDS")
	}
	var web []string
	for _, m := range regexp.MustCompile(`"([a-z]+)"`).FindAllStringSubmatch(list[1], -1) {
		web = append(web, m[1])
	}
	if !slices.Equal(web, lockKinds[:]) {
		t.Errorf("the kinds of detail are %v in locks-scene.ts and %v on the desktop", web, lockKinds)
	}
}

// What the web interface scatters by lockNoise is where the desktop scatters it: the same numbers come out of both. The values here are
// those that the desktop computes, which locks-draw.test.ts holds the web interface to.
func TestLockNoiseHasTheValuesThatTheWebInterfaceHolds(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "locks-draw.test.ts"))
	if err != nil {
		t.Skip("the tests of the web interface have not been written yet")
	}
	found := regexp.MustCompile(`\[(\d+), (\d+), ([0-9.]+)\]`).FindAllStringSubmatch(string(text), -1)
	if len(found) < 10 {
		t.Fatalf("locks-draw.test.ts holds %d values of lockNoise, fewer than 10", len(found))
	}
	for _, m := range found {
		i, _ := strconv.Atoi(m[1])
		salt, _ := strconv.Atoi(m[2])
		want, _ := strconv.ParseFloat(m[3], 64)
		if got := float64(lockNoise(i, salt)); math.Abs(got-want) > 1e-9 {
			t.Errorf("lockNoise(%d, %d) is %v on the desktop, and the test of the web interface holds it to %v", i, salt, got, want)
		}
	}
}

// The motion of the locks is made of many small details, each with a rate and a phase of its own: no two parts sway together.
func TestTheLocksHaveManyDetailsThatMoveByThemselves(t *testing.T) {
	source := lockGoSource(t)
	source = lockComments.ReplaceAllString(source, "")
	var calls []string
	for _, at := range regexp.MustCompile(`l\.sway\(`).FindAllStringIndex(source, -1) {
		// The three arguments of the call, which end where its parenthesis does.
		depth, end := 0, at[1]-1
		for ; end < len(source); end++ {
			if source[end] == '(' {
				depth++
			}
			if source[end] == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		calls = append(calls, source[at[1]:end])
	}
	rates := map[string]bool{}
	for _, call := range calls {
		// amplitude, rate, offset: the first two commas that are not inside a parenthesis.
		var parts []string
		depth, from := 0, 0
		for i, c := range call {
			switch c {
			case '(':
				depth++
			case ')':
				depth--
			case ',':
				if depth == 0 {
					parts = append(parts, strings.TrimSpace(call[from:i]))
					from = i + 1
				}
			}
		}
		parts = append(parts, strings.TrimSpace(call[from:]))
		if len(parts) != 3 {
			t.Errorf("sway(%s) has %d arguments", call, len(parts))
			continue
		}
		rates[strings.ReplaceAll(parts[1], " ", "")] = true
	}
	if len(calls) < 30 {
		t.Errorf("the locks sway in %d places, fewer than the 30 of a scene of this many details", len(calls))
	}
	if len(rates) < 25 {
		t.Errorf("the locks sway at %d different rates, fewer than the 25 that give each detail a pace of its own", len(rates))
	}
}
