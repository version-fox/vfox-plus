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

// The loom of the web interface (mygo/web/src/loom-*.ts) is the loom of the desktop and the phone in another language, and the three
// show one scene: where each part stands, how big it is, how fast it moves and how far a touch pushes it are the same numbers on
// each. Nothing here runs the TypeScript; it reads it, and holds each function of the one to the numbers of the function of the
// other, which a mistyped 0.21 for 0.12 is not; and the numbers that the small functions give (the hash of a thread, the bump of a
// light, the drape of a fold, the place of the shuttle at a moment) are in a table that the tests of both languages hold to.

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// loomWebSource is the text of the loom-*.ts files of the web interface that name lists.
func loomWebSource(t *testing.T, names ...string) string {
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

// loomGoSource is the text of the files of the loom of the desktop.
func loomGoSource(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	for _, name := range []string{"loom.go", "loom_state.go", "loom_cloth.go", "loom_parts.go"} {
		text, err := os.ReadFile(name) //nolint:gosec // A source of the loom, from the list above.
		if err != nil {
			t.Fatal(err)
		}
		all.Write(text)
		all.WriteByte('\n')
	}
	return all.String()
}

var (
	loomComments = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	loomStrings  = regexp.MustCompile("\"(?:[^\"\\\\\\n]|\\\\.)*\"|`[^`]*`")
	loomNumbers  = regexp.MustCompile(`(?:^|[^\w.])((?:0[xX][0-9a-fA-F]+)|(?:\d+(?:\.\d+)?(?:[eE][-+]?\d+)?))`)
)

// loomArrays is the length of an array type, as `[3]float32{...}` has it.
var loomArrays = regexp.MustCompile(`\[[0-9]+\]([A-Za-z])`)

// loomBodyStart is where the body of a function begins: its brace that ends a line, since the braces that come before are those of the
// type that a function of the web interface returns.
var loomBodyStart = regexp.MustCompile(`\{[ \t]*\n`)

// loomBody is the body of the function or method name in source, between its braces; "" if there is none.
func loomBody(source, name string, typescript bool) string {
	var start *regexp.Regexp
	if typescript {
		start = regexp.MustCompile(`(?m)^\s*(?:export\s+)?(?:function\s+)?` + regexp.QuoteMeta(name) + `\s*\(`)
	} else {
		start = regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?` + regexp.QuoteMeta(name) + `\(`)
	}
	for _, found := range start.FindAllStringIndex(source, -1) {
		// The parameters end where their parentheses do; the body begins at the next brace that ends a line.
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
		// A call of the function on a line of its own has no body: what follows its parentheses is not a brace or a type.
		if after := strings.TrimLeft(source[i+1:], " \t"); typescript && !strings.HasPrefix(after, "{") && !strings.HasPrefix(after, ":") {
			continue
		}
		// A function of the desktop that is one line long has its brace on that line, which no signature of the desktop has one in
		// otherwise; the body of one of the web interface begins where a brace ends a line, since its types may have braces.
		open := -1
		if line, _, _ := strings.Cut(source[i:], "\n"); !typescript && strings.Contains(line, "{") && strings.Contains(line, "}") {
			open = strings.Index(line, "{")
		}
		if open < 0 {
			found := loomBodyStart.FindStringIndex(source[i:])
			if found == nil {
				return ""
			}
			open = found[0]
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

// loomLiterals are the numbers that the text of a function writes, other than 0 and 1, which every function writes for its own
// reasons, sorted.
func loomLiterals(body string) []float64 {
	body = loomComments.ReplaceAllString(body, "")
	body = loomStrings.ReplaceAllString(body, `""`)
	// The length of an array type is syntax of the desktop's language, not a number that the function writes.
	body = loomArrays.ReplaceAllString(body, "$1")
	var found []float64
	for _, m := range loomNumbers.FindAllStringSubmatch(body, -1) {
		var value float64
		if strings.HasPrefix(strings.ToLower(m[1]), "0x") {
			n, err := strconv.ParseUint(m[1][2:], 16, 64)
			if err != nil {
				continue
			}
			value = float64(n)
		} else {
			v, err := strconv.ParseFloat(m[1], 64)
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

// loomOnlyIn lists the numbers of a that b lacks, as a multiset difference.
func loomOnlyIn(a, b []float64) []float64 {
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

func loomSorted(values []float64) []float64 {
	if len(values) == 0 {
		return nil
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return sorted
}

// loomTwins are the functions of the loom of the desktop and what they are called in the web interface: the name of a function is
// the same on both, except where listed. A function that has no twin is listed with the reason.
var loomTwins = map[string]string{
	"loom": "drawLoom", "loomBell": "bell", "loomSine": "sine", "loomHash": "hash", "loomSmooth": "smooth", "clamp32": "clamp",
	"loomDrape": "drape", "loomHeight": "loomHeight", "loomIcon": "loomIcon", "loomOpOf": "loomOpOf",
}

// loomAlone are the functions that the web interface does not have a twin of, and why.
var loomAlone = map[string]string{
	"loomStateOf":  "the web interface keeps the state with the context of its picture, and watches the events of its canvas as the pictures of it do",
	"newLoomState": "the web interface makes its state where it keeps it", "watchLoom": "the events of the canvas",
	"begin": "the springs of the web interface are those of the motion scheme, which step by the clock of the canvas", "ease": "same",
	"put": "same", "kick": "same", "has": "the leave-out of the kinds of detail is a module's mask there", "loomDrawn": "same",
	"span": "the texts of the canvas are laid out by it", "measure": "same", "sdkPath": "the paths of the shapes are made by the canvas painter",
	"nameOf": "the names are cut where they are written", "loomRect": "Go's rectangle", "rowY": "a sum of two names",
	"fallen": "the middle weight, one expression", "write": "the text of the canvas is written by the painter",
}

// Each function of the loom of the desktop writes the numbers that its twin of the web interface writes: where things stand, how big
// they are, how long and how far they move and how much they are pushed. The few numbers that only one of them writes are what the
// languages need and the other leaves to its library (the rest of a spring, how a text is cut), and are listed in loomDifferences.
func TestTheLoomOfTheWebInterfaceHasTheNumbersOfTheDesktops(t *testing.T) {
	goSource := loomGoSource(t)
	webSource := loomWebSource(t, "loom-state.ts", "loom-cloth.ts", "loom-parts.ts", "loom-draw.ts")
	declared := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?(\w+)\(`).FindAllStringSubmatch(goSource, -1)
	seen := map[string]bool{}
	for _, m := range declared {
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		if _, alone := loomAlone[name]; alone {
			continue
		}
		twin, renamed := loomTwins[name]
		if !renamed {
			twin = name
		}
		goBody := loomBody(goSource, name, false)
		webBody := loomBody(webSource, twin, true)
		if goBody == "" || webBody == "" {
			t.Errorf("%s: no body found (desktop %t, web %t as %s)", name, goBody != "", webBody != "", twin)
			continue
		}
		desktop, web := loomLiterals(goBody), loomLiterals(webBody)
		allowed := loomDifferences[name]
		if only := loomOnlyIn(desktop, web); !slices.Equal(only, loomSorted(allowed.desktop)) {
			t.Errorf("%s: the desktop has numbers that the web interface lacks: %v (allowed %v)", name, only, allowed.desktop)
		}
		if only := loomOnlyIn(web, desktop); !slices.Equal(only, loomSorted(allowed.web)) {
			t.Errorf("%s: the web interface has numbers that the desktop lacks: %v (allowed %v)", name, only, allowed.web)
		}
	}
	for name := range loomAlone {
		if !seen[name] {
			t.Errorf("%s is listed as a function of the loom of the desktop with no twin, and there is none", name)
		}
	}
	if len(seen) < 60 {
		t.Errorf("only %d functions of the loom of the desktop were found", len(seen))
	}
	// The line under the picture is placed by the painting on the web interface (its queued chip is that of the other pictures),
	// which is why it is not in the list; the clock is the one formula.
	if !strings.Contains(goSource, "math.Sin(2*math.Pi*phase*hz + offset)") || !strings.Contains(webSource, "Math.sin(2 * Math.PI * phase * hz + offset)") {
		t.Error("the sine of the clock of the loom is not sin(2π · phase · hz + offset) on both")
	}
}

// loomDifference is the numbers that one of two twins writes and the other does not, which are listed with the reason.
type loomDifference struct{ desktop, web []float64 }

// loomDifferences are listed by the name of the function on the desktop.
var loomDifferences = map[string]loomDifference{
	// The toolkit of the desktop turns by degrees, where the canvas turns by radians: the one writes 180 to make the other's angle its own.
	"weightRow": {desktop: []float64{180}},
	"shuttle":   {desktop: []float64{180}},
	"piece":     {desktop: []float64{180}},
	// The desktop ranges over an array whose length is that of its type (loomArrays), where the web interface counts up to it.
	"laying": {web: []float64{4}},
	"shaft":  {web: []float64{3}},
	"wave":   {web: []float64{3}},
}

// The constants of the loom are the same on all three: the sizes of the cloth and of its parts, how fast it is struck, the springs by
// their numbers, the kinds of detail and the shapes of the weights.
func TestTheConstantsOfTheLoomOfTheWebInterfaceAreTheDesktops(t *testing.T) {
	state := loomWebSource(t, "loom-state.ts")
	every := loomWebSource(t, "loom-state.ts", "loom-cloth.ts", "loom-parts.ts", "loom-draw.ts")
	number := func(source, name string) float64 {
		t.Helper()
		found := regexp.MustCompile(`(?m)^(?:export )?const ` + name + ` = ([0-9.]+);`).FindStringSubmatch(source)
		if found == nil {
			t.Fatalf("no number %s", name)
		}
		value, err := strconv.ParseFloat(found[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	for name, want := range map[string]float64{
		"THREAD_PITCH": threadPitch, "ROW_HEIGHT": rowHeight, "NAME_COLUMN": nameColumn, "LABEL_ROOM": labelRoom, "BEAM_HEIGHT": beamHeight,
		"LOOM_MAX_ROWS": loomMaxRows, "MIN_LOOSE": minLoose, "MAX_GHOSTS": maxGhosts, "GHOST_HEIGHT": ghostHeight, "CORD_LENGTH": cordLength,
		"WEIGHT_SIZE": weightSize, "PASS_RATE": passRate, "MAX_WEIGHTS": maxWeights, "LONGEST_STEP": longestStep.Seconds(),
		"FIRST_STEP": firstStep.Seconds(), "CHEER_KICK": cheerKick, "STRIKE_KICK": strikeKick, "RECOIL_KICK": recoilKick, "THROW_KICK": throwKick,
		"FALL_DROP": fallDrop, "FALL_KICK": fallKick, "GLOW_HOLD": glowHold, "DIM_HOLD": dimHold, "SNAP_GAP": snapGap, "NARROW_PICTURE": narrowPicture,
	} {
		if got := number(every, name); math.Abs(got-want) > 1e-12 {
			t.Errorf("%s is %v in the loom of the web interface and %v in the loom of the desktop", name, got, want)
		}
	}
	// The places where a stripe breaks and where it is cut, by what the task does.
	for name, want := range map[string][4]float32{"SNAP_AT": snapAt, "CUT_AT": cutAt} {
		found := regexp.MustCompile(`(?m)^(?:export )?const ` + name + `[^=]*= \[([^\]]*)\]`).FindStringSubmatch(every)
		if found == nil {
			t.Errorf("no table %s in the loom of the web interface", name)
			continue
		}
		var have []float32
		for _, m := range regexp.MustCompile(`[0-9.]+`).FindAllString(found[1], -1) {
			v, _ := strconv.ParseFloat(m, 64)
			have = append(have, float32(v))
		}
		if !slices.Equal(have, want[:]) {
			t.Errorf("%s is %v in the loom of the web interface and %v in the loom of the desktop", name, have, want)
		}
	}
	// The springs of the light are the same numbers.
	for name, want := range map[string]struct{ damping, stiffness float64 }{
		"GLOW_SPRING": {float64(glowSpring.Damping), float64(glowSpring.Stiffness)}, "PULSE_SPRING": {float64(pulseSpring.Damping), float64(pulseSpring.Stiffness)},
	} {
		found := regexp.MustCompile(`(?m)^(?:export )?const ` + name + `[^=]*= \{\s*damping:\s*([0-9.]+),\s*stiffness:\s*([0-9.]+)`).FindStringSubmatch(every)
		if found == nil {
			t.Errorf("no spring %s in the loom of the web interface", name)
			continue
		}
		damping, _ := strconv.ParseFloat(found[1], 64)
		stiffness, _ := strconv.ParseFloat(found[2], 64)
		if damping != want.damping || stiffness != want.stiffness {
			t.Errorf("%s is {%v, %v} in the loom of the web interface and {%v, %v} in the loom of the desktop", name, damping, stiffness, want.damping, want.stiffness)
		}
	}
	// The numbers of the springs and of the kinds of detail, in the order that the desktop numbers them.
	springs := map[string]int{"presence": lPresence, "gazeX": lGazeX, "gazeY": lGazeY, "press": lPress, "beat": lBeat, "fly": lFly, "row": lRow, "cheer": lCheer,
		"glow": lGlow, "dim": lDim, "stamp": lStamp, "fall": lFall, "pulse": lPulse, "weight0": lWeight0}
	details := map[string]int{}
	for i, name := range LoomKinds {
		details[name] = i
	}
	for name, want := range map[string]map[string]int{"L": springs, "DETAIL": details} {
		have := table2(t, state, name)
		if !maps2Equal(have, want) {
			t.Errorf("%s is %v in loom-state.ts and %v in the loom of the desktop", name, have, want)
		}
	}
	if found := regexp.MustCompile(`export const DETAIL_COUNT = (\d+);`).FindStringSubmatch(state); found == nil || found[1] != strconv.Itoa(int(detailCount)) {
		t.Errorf("DETAIL_COUNT is %v in loom-state.ts and %d in the loom of the desktop", found, detailCount)
	}
	// The weights are the same shapes in the same order: those of the avatars that the web interface numbers.
	found := regexp.MustCompile(`export const WEIGHT_SHAPES = \[([^\]]*)\]`).FindStringSubmatch(loomWebSource(t, "loom-parts.ts", "loom-state.ts"))
	if found == nil {
		t.Fatal("the loom of the web interface has no WEIGHT_SHAPES")
	}
	var indices []int
	for _, m := range regexp.MustCompile(`\d+`).FindAllString(found[1], -1) {
		n, _ := strconv.Atoi(m)
		indices = append(indices, n)
	}
	if len(indices) != len(loomShapes) {
		t.Fatalf("the web interface has %d shapes of weights and the desktop %d", len(indices), len(loomShapes))
	}
	for i, n := range indices {
		if n >= len(shapes.AvatarShapes) || !slices.Equal(shapes.AvatarShapes[n].Cubics, loomShapes[i]) {
			t.Errorf("the weight %d is the shape %d of the avatars on the web interface, which is not the shape of the desktop's", i, n)
		}
	}
}

// loomGolden is what the small functions of the loom give for the arguments that are listed, which the desktop works out and the tests of
// the web interface hold their own functions to (loom-state.test.ts has the same table): the hash of a thread, the bump of a light, the
// drape of a fold, the sine of the clock, the smooth step, the height of a stripe by its story and the place of the shuttle at a moment.
type loomGolden struct {
	Hash   [][3]float64 `json:"hash"`
	Smooth [][2]float64 `json:"smooth"`
	Bell   [][3]float64 `json:"bell"`
	Sine   [][4]float64 `json:"sine"`
	Drape  [][2]float64 `json:"drape"`
	Height [][3]float64 `json:"height"`
	Pass   [][3]float64 `json:"pass"`
}

// loomGoldenWork works the table out with the functions of the desktop.
func loomGoldenWork() loomGolden {
	var g loomGolden
	for i := range 8 {
		for _, salt := range []uint32{71, 72, 73, 74} {
			g.Hash = append(g.Hash, [3]float64{float64(i), float64(salt), roundTo(loomHash(i, salt))})
		}
	}
	for _, u := range []float32{-0.5, 0, 0.1, 0.25, 0.5, 0.75, 0.9, 1, 1.5} {
		g.Smooth = append(g.Smooth, [2]float64{roundTo(u), roundTo(loomSmooth(u))})
	}
	for _, d := range []float32{0, 10, 30, 50, 70, 99, 100, 140} {
		g.Bell = append(g.Bell, [3]float64{roundTo(d), 100, roundTo(loomBell(d, 100))})
	}
	g.Bell = append(g.Bell, [3]float64{40, 260, roundTo(loomBell(40, 260))}, [3]float64{200, 260, roundTo(loomBell(200, 260))})
	for _, c := range [][3]float64{{0, 1, 0}, {0.25, 1, 0}, {0.37, 0.31, 0.9}, {1.5, 0.77, 2.6}, {12.3, 0.9, 1.1}, {0.5, 0.19, 0.4}} {
		g.Sine = append(g.Sine, [4]float64{c[0], c[1], c[2], roundTo(loomSine(c[0], c[1], c[2]))})
	}
	for _, u := range []float32{0, 0.2, 0.4, 0.5, 0.7, 1} {
		g.Drape = append(g.Drape, [2]float64{roundTo(u), roundTo(loomDrape(u))})
	}
	for op := loomOp(0); op <= opUpdateAll; op++ {
		for k, status := range []string{scene.StatusQueued, scene.StatusRunning, scene.StatusSucceeded, scene.StatusFailed, scene.StatusCancelled} {
			g.Height = append(g.Height, [3]float64{float64(op), float64(k), roundTo(loomHeight(op, status))})
		}
	}
	for _, phase := range []float64{0, 0.3, 0.9, 1.4, 1.9, 2.6, 3.1, 7.77} {
		sc := &loomScene{st: newLoomState(), phase: phase}
		sc.sweep()
		g.Pass = append(g.Pass, [3]float64{phase, roundTo(sc.pos), float64(sc.dir)})
	}
	return g
}

// roundTo is x rounded to six places, which is as far as a float32 is the same on both.
func roundTo(x float32) float64 { return math.Round(float64(x)*1e6) / 1e6 }

// The numbers that the small functions give are the same on the desktop and in the web interface: the table that the desktop works out
// is the table that loom-state.test.ts holds its functions to.
func TestTheSmallFunctionsOfTheLoomGiveTheNumbersOfTheWebInterfaceTable(t *testing.T) {
	desktop := loomGoldenWork()
	if dir := os.Getenv("VFOX_PLUS_LOOM_GOLDEN"); dir != "" {
		out, _ := json.MarshalIndent(desktop, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, "loom-golden.json"), out, 0o644); err != nil { //nolint:gosec // The table is for the developer to read and to commit, in the folder that they named.
			t.Fatal(err)
		}
	}
	source := loomWebSource(t, "loom-state.test.ts")
	found := regexp.MustCompile(`(?s)LOOM_GOLDEN = (\{.*?\n\});`).FindStringSubmatch(source)
	if found == nil {
		t.Fatal("loom-state.test.ts has no LOOM_GOLDEN")
	}
	// The table is written as an object of TypeScript, which is JSON with its keys bare.
	text := regexp.MustCompile(`(?m)^(\s*)(\w+):`).ReplaceAllString(found[1], `$1"$2":`)
	text = regexp.MustCompile(`,(\s*[\]}])`).ReplaceAllString(text, "$1")
	var web loomGolden
	if err := json.Unmarshal([]byte(text), &web); err != nil {
		t.Fatalf("LOOM_GOLDEN is no table: %v", err)
	}
	if got, want := loomGoldenRows(web), loomGoldenRows(desktop); !slices.Equal(got, want) {
		for i := range min(len(got), len(want)) {
			if got[i] != want[i] {
				t.Errorf("the table of the web interface has %s where the desktop works out %s", got[i], want[i])
				break
			}
		}
		t.Errorf("the table of the web interface has %d rows, the desktop works out %d", len(got), len(want))
	}
}

// loomGoldenRows are the rows of the table as text, to compare them.
func loomGoldenRows(g loomGolden) []string {
	var rows []string
	add := func(name string, values ...float64) {
		row := name
		for _, v := range values {
			row += " " + strconv.FormatFloat(v, 'f', 6, 64)
		}
		rows = append(rows, row)
	}
	for _, r := range g.Hash {
		add("hash", r[:]...)
	}
	for _, r := range g.Smooth {
		add("smooth", r[:]...)
	}
	for _, r := range g.Bell {
		add("bell", r[:]...)
	}
	for _, r := range g.Sine {
		add("sine", r[:]...)
	}
	for _, r := range g.Drape {
		add("drape", r[:]...)
	}
	for _, r := range g.Height {
		add("height", r[:]...)
	}
	for _, r := range g.Pass {
		add("pass", r[:]...)
	}
	return rows
}

// table2 is the numbers of the table name of the file source of the web interface, by their names.
func table2(t *testing.T, source, name string) map[string]int {
	t.Helper()
	found := regexp.MustCompile(`(?s)export const ` + name + ` = \{(.*?)\} as const;`).FindStringSubmatch(source)
	if found == nil {
		t.Fatalf("no table %s", name)
	}
	have := map[string]int{}
	for _, m := range regexp.MustCompile(`(\w+):\s*(\d+)`).FindAllStringSubmatch(found[1], -1) {
		have[m[1]], _ = strconv.Atoi(m[2])
	}
	return have
}

func maps2Equal(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}
