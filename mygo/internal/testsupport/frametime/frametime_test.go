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

package frametime

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// The budgets are the machine of the budgets', which a machine that is as fast as it, or faster, is held to as they are: a machine that
// paints the empty window in less than 2.2 ms is not held to less than 8 ms.
func TestAMachineThatIsNoSlowerThanTheOneOfTheBudgetsIsNotStretched(t *testing.T) {
	for name, m := range map[string]Machine{
		"the machine of the budgets": {Empty: EmptyReference, CPU: CPUReference},
		"a faster one":               {Empty: EmptyReference / 2, CPU: CPUReference / 3},
		"one that was not measured":  {},
	} {
		if got := m.Stretch(); got != 1 {
			t.Errorf("%s stretches the budgets %.2f times, want 1", name, got)
		}
		if got := m.Budget(8 * time.Millisecond); got != 8*time.Millisecond {
			t.Errorf("%s holds the 8 ms to %v", name, got)
		}
	}
}

// A machine that is slower at either of the two measures stretches the budgets by the slower of them: the empty window is the painting of
// the renderer, and the work of the processor is the code that draws, and a runner of CI is slower at the second than at the first.
func TestAMachineThatIsSlowerStretchesTheBudgetsByTheSlowerOfWhatItIsMeasuredBy(t *testing.T) {
	for _, c := range []struct {
		name string
		m    Machine
		want float64
	}{
		{"slower at the empty window", Machine{Empty: EmptyReference * 3 / 2, CPU: CPUReference}, 1.5},
		{"slower at the work of the processor", Machine{Empty: EmptyReference, CPU: CPUReference * 7 / 4}, 1.75},
		{"slower at both, the work more", Machine{Empty: EmptyReference * 6 / 5, CPU: CPUReference * 2}, 2},
		{"slower at both, the empty window more", Machine{Empty: EmptyReference * 5 / 2, CPU: CPUReference * 2}, 2.5},
	} {
		if got := c.m.Stretch(); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: the budgets stretch %.4f times, want %.4f", c.name, got, c.want)
		}
		if got, want := c.m.Budget(16*time.Millisecond), time.Duration(c.want*float64(16*time.Millisecond)); got != want {
			t.Errorf("%s: the 16 ms are held to %v, want %v", c.name, got, want)
		}
	}
}

// The stretch is no more than three times, whatever the machine says: a machine that is slower than that says nothing of the frames, and
// a frame that costs more than three times its budget is over it.
func TestTheStretchIsNoMoreThanItsLimit(t *testing.T) {
	for _, m := range []Machine{
		{Empty: 4 * EmptyReference, CPU: CPUReference},
		{Empty: EmptyReference, CPU: 10 * CPUReference},
		{Empty: time.Second, CPU: time.Minute},
	} {
		if got := m.Stretch(); got != StretchLimit {
			t.Errorf("%v stretches the budgets %.2f times, want the limit, %d", m, got, StretchLimit)
		}
		if got, want := m.Budget(8*time.Millisecond), 24*time.Millisecond; got != want {
			t.Errorf("%v holds the 8 ms to %v, want %v", m, got, want)
		}
	}
}

// What a measure logs says what the machine takes, and by how much the budgets that are logged with it were stretched: for the speed of
// the machine and for its processors, each of them, where the machine says how many it has. A machine that does not says no more than
// what it was stretched by.
func TestAMachineSaysWhatItTakesAndWhatItStretches(t *testing.T) {
	for _, c := range []struct {
		name string
		m    Machine
		want []string
		not  string
	}{
		{"one that does not say its processors", Machine{Empty: 3300 * time.Microsecond, CPU: 5600 * time.Microsecond},
			[]string{"the empty window takes 3.3ms", "the work of the shapes 5.6ms", "stretches the budgets 1.50 times"}, "processors"},
		{"one with two", Machine{Empty: 3300 * time.Microsecond, CPU: 5600 * time.Microsecond, Processors: 2},
			[]string{"the empty window takes 3.3ms", "the work of the shapes 5.6ms", "stretches the budgets 3.00 times", "1.50 for the speed of the machine", "2.00 for its 2 processors"}, ""},
		{"one with sixteen", Machine{Empty: EmptyReference, CPU: CPUReference, Processors: 16},
			[]string{"stretches the budgets 1.00 times", "1.00 for the speed of the machine", "1.00 for its 16 processors"}, ""},
		{"one with one", Machine{Empty: 3300 * time.Microsecond, CPU: 5600 * time.Microsecond, Processors: 1},
			[]string{"stretches the budgets 6.00 times", "4.00 for its 1 processor)"}, ""},
	} {
		got := c.m.String()
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s says %q, want it to say %q", c.name, got, want)
			}
		}
		if c.not != "" && strings.Contains(got, c.not) {
			t.Errorf("%s says %q, want it to say nothing of %q", c.name, got, c.not)
		}
	}
}

// The budgets stretch by how many times fewer the processors are than the four that the application uses at the most, and by nothing
// where they are four or more: the stretch is a function of the number alone, which is what holds a machine of two processors to twice
// the budgets and a machine of sixteen to the budgets. Each of these would be wrong if the factor were dropped, applied above four (where
// it would hold a machine of sixteen to less than the budgets), turned the other way or taken from another reference.
func TestTheProcessorsStretchTheBudgetsByHowManyTimesFewerTheyAreThanFour(t *testing.T) {
	for _, c := range []struct {
		processors int
		want       float64
	}{
		{1, 4}, {2, 2}, {3, 4.0 / 3}, {4, 1}, {5, 1}, {8, 1}, {16, 1}, {64, 1},
		// A machine that was not told how many it has (0, and a number that is none) is not stretched for them.
		{0, 1}, {-1, 1},
	} {
		if got := ProcessorsStretch(c.processors); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%d processors stretch the budgets %.4f times, want %.4f", c.processors, got, c.want)
		}
	}
	if ProcessorsReference != 4 {
		t.Errorf("the budgets are held with %d processors: these cases are those of four", ProcessorsReference)
	}
}

// A machine is stretched by the speed of its cores, up to the limit, times its processors, which the limit does not hold: nothing changes
// at four processors or more, and the speed's stretch is the one that was, below them.
func TestAMachineIsStretchedByItsSpeedAndByItsProcessors(t *testing.T) {
	quick := Machine{Empty: EmptyReference, CPU: CPUReference}
	for _, c := range []struct {
		name       string
		m          Machine
		speed, all float64
	}{
		{"a quick machine of four", Machine{Empty: quick.Empty, CPU: quick.CPU, Processors: 4}, 1, 1},
		{"a quick machine of sixteen", Machine{Empty: quick.Empty, CPU: quick.CPU, Processors: 16}, 1, 1},
		{"a slow machine of four", Machine{Empty: EmptyReference * 3 / 2, CPU: CPUReference, Processors: 4}, 1.5, 1.5},
		{"a slow machine of sixteen", Machine{Empty: EmptyReference, CPU: CPUReference * 7 / 4, Processors: 16}, 1.75, 1.75},
		{"a quick machine of three", Machine{Empty: quick.Empty, CPU: quick.CPU, Processors: 3}, 1, 4.0 / 3},
		{"a quick machine of two", Machine{Empty: quick.Empty, CPU: quick.CPU, Processors: 2}, 1, 2},
		{"a quick machine of one", Machine{Empty: quick.Empty, CPU: quick.CPU, Processors: 1}, 1, 4},
		{"a slow machine of two", Machine{Empty: EmptyReference * 3 / 2, CPU: CPUReference, Processors: 2}, 1.5, 3},
		{"a slow machine of one", Machine{Empty: EmptyReference, CPU: CPUReference * 2, Processors: 1}, 2, 8},
		// The limit holds the speed and not the processors: a machine that is five times slower and has one is stretched by three times four.
		{"a machine slower than the limit, of one processor", Machine{Empty: 5 * EmptyReference, CPU: CPUReference, Processors: 1}, StretchLimit, StretchLimit * 4},
		{"a machine slower than the limit, of sixteen", Machine{Empty: 5 * EmptyReference, CPU: CPUReference, Processors: 16}, StretchLimit, StretchLimit},
		{"a machine that does not say its processors", Machine{Empty: EmptyReference * 3 / 2, CPU: CPUReference}, 1.5, 1.5},
	} {
		if got := c.m.SpeedStretch(); math.Abs(got-c.speed) > 1e-9 {
			t.Errorf("%s: the speed stretches the budgets %.4f times, want %.4f", c.name, got, c.speed)
		}
		if got := c.m.Stretch(); math.Abs(got-c.all) > 1e-9 {
			t.Errorf("%s: the budgets stretch %.4f times, want %.4f", c.name, got, c.all)
		}
		if got, want := c.m.Budget(16*time.Millisecond), time.Duration(c.all*float64(16*time.Millisecond)); got != want {
			t.Errorf("%s: the 16 ms are held to %v, want %v", c.name, got, want)
		}
	}
}

// A test with a rule of its own stretches it by the processors that the process has when it asks, and not by those that it had when the
// test began, or by the cores of the machine.
func TestTheProcessorsNowAreThoseThatTheProcessHasWhenItIsAsked(t *testing.T) {
	was := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(was)
	for _, c := range []struct {
		processors int
		want       float64
	}{{1, 4}, {2, 2}, {3, 4.0 / 3}, {4, 1}, {7, 1}} {
		runtime.GOMAXPROCS(c.processors)
		if got := ProcessorsNow(); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("with %d processors a rule of its own is stretched %.4f times, want %.4f", c.processors, got, c.want)
		}
	}
}

// A machine is measured with the processors that the process has as it is measured, and not with those that it had when the test began.
func TestAMachineIsMeasuredWithTheProcessorsThatTheProcessHas(t *testing.T) {
	was := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(was)
	for _, processors := range []int{1, 2, 3, 4, 7} {
		runtime.GOMAXPROCS(processors)
		m := Measured(3*time.Millisecond, 6*time.Millisecond)
		if m.Processors != processors || m.Empty != 3*time.Millisecond || m.CPU != 6*time.Millisecond {
			t.Errorf("with %d processors the machine is %+v, want them and the 3 ms and the 6 ms that it was measured by", processors, m)
		}
	}
}

// Where a test keeps the best of its attempts, the machine that it is held to is the fastest that it measured, at each of the two
// measures: one that was busy at the empty window in one attempt and at the work in another is as fast as the least of each.
func TestTheFastestOfTwoMachinesIsTheFastestAtEachMeasure(t *testing.T) {
	a := Machine{Empty: 4 * time.Millisecond, CPU: 5 * time.Millisecond, Processors: 2}
	b := Machine{Empty: 3 * time.Millisecond, CPU: 9 * time.Millisecond, Processors: 4}
	// The one that had more processors is the faster at them, which a process whose attempts had different numbers of them (a test that
	// sets them) is held to the budgets of.
	want := Machine{Empty: 3 * time.Millisecond, CPU: 5 * time.Millisecond, Processors: 4}
	if got := a.Fastest(b); got != want {
		t.Errorf("the fastest of %+v and %+v is %+v, want %+v", a, b, got, want)
	}
	if got := b.Fastest(a); got != want {
		t.Errorf("the fastest of %+v and %+v is %+v, want %+v", b, a, got, want)
	}
	// One that does not say how many it has (0) is not the faster for it, nor the slower.
	c := Machine{Empty: 3 * time.Millisecond, CPU: 5 * time.Millisecond}
	if got := c.Fastest(a).Processors; got != 2 {
		t.Errorf("the fastest of a machine that does not say its processors and one of two has %d, want 2", got)
	}
}

func TestAPercentileIsTheTimeThatAShareOfTheFramesTookLessThan(t *testing.T) {
	var times []time.Duration
	for _, ms := range []int{9, 3, 7, 1, 5, 10, 2, 8, 4, 6} {
		times = append(times, time.Duration(ms)*time.Millisecond)
	}
	for _, c := range []struct {
		share float64
		want  time.Duration
	}{{0, time.Millisecond}, {0.5, 6 * time.Millisecond}, {0.95, 10 * time.Millisecond}, {1, 10 * time.Millisecond}, {7, 10 * time.Millisecond}} {
		if got := Percentile(times, c.share); got != c.want {
			t.Errorf("the percentile %.2f is %v, want %v", c.share, got, c.want)
		}
	}
	if got := times[0]; got != 9*time.Millisecond {
		t.Errorf("the frames were sorted in place: the first is %v", got)
	}
	if got := Percentile(nil, 0.5); got != 0 {
		t.Errorf("the percentile of no frames is %v, want 0", got)
	}
}

// A machine is measured by the least of its tries, which is not the first and is not the sum.
func TestTheLeastOfTheTriesIsWhatTheWorkTook(t *testing.T) {
	calls := 0
	got := Least(CPUTries, func() {
		if calls++; calls == 1 {
			time.Sleep(60 * time.Millisecond)
		}
	})
	if calls != CPUTries {
		t.Errorf("the work was done %d times, want %d", calls, CPUTries)
	}
	if got >= 30*time.Millisecond {
		t.Errorf("the least of the tries is %v, where the first took 60 ms and the others none", got)
	}
}

// The empty window is painted Frames times, and the time that it takes is that of the painting (image) and not of the drawing of the frame
// before it (frame).
func TestTheEmptyWindowIsTimedByThePaintingOfEachFrame(t *testing.T) {
	var order []string
	got := EmptyWindow(
		func() { order = append(order, "frame"); time.Sleep(2 * time.Millisecond) },
		func() { order = append(order, "image") },
	)
	if len(order) != 2*Frames {
		t.Fatalf("the window was drawn and painted %d times, want %d each", len(order)/2, Frames)
	}
	for i, step := range order {
		if want := []string{"frame", "image"}[i%2]; step != want {
			t.Fatalf("step %d is the %s, want the %s: each frame is drawn and then painted", i, step, want)
		}
	}
	if got >= time.Millisecond {
		t.Errorf("the empty window took %v, where the painting did nothing and the drawing took 2 ms: the drawing was timed", got)
	}
}

// Skip skips where a frame cannot be held to a time, and does not where it can: with the race detector and with the counters of the
// coverage, which the unit tests of CI have, and not without them, which is how the tests of the list are run again; and with fewer than
// MinProcessors processors, whatever else. A test that it lets go on has at most ProcessorsReference processors, and the process has what it
// had when the test ends.
func TestATestThatHoldsAFrameToATimeSkipsWhereAFrameCannotBeHeldToOne(t *testing.T) {
	was := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(was)
	counting := raceDetector || testing.CoverMode() != ""
	for _, c := range []struct {
		processors int
		runs       bool
		has        int
	}{{1, false, 0}, {2, !counting, 2}, {4, !counting, 4}, {8, !counting, 4}} {
		runtime.GOMAXPROCS(c.processors)
		ran, has := false, 0
		t.Run(strconv.Itoa(c.processors), func(t *testing.T) {
			Skip(t)
			ran, has = true, runtime.GOMAXPROCS(0)
		})
		if ran != c.runs {
			t.Errorf("with %d processors, the race detector %v and the coverage %q, the test ran past Skip: %v, want %v", c.processors, raceDetector, testing.CoverMode(), ran, c.runs)
		}
		if ran && has != c.has {
			t.Errorf("with %d processors the test that goes on has %d, want %d", c.processors, has, c.has)
		}
		if got := runtime.GOMAXPROCS(0); got != c.processors {
			t.Errorf("after the test the process has %d processors, want the %d that it had", got, c.processors)
		}
	}
}

// What a skipped test says is why: the race detector, the counters of the coverage, or too few processors, and how many it needs.
func TestWhyATestThatTimesAFrameIsSkipped(t *testing.T) {
	for _, c := range []struct {
		name       string
		race       bool
		cover      string
		processors int
		says       []string // Nothing where the test is not skipped.
	}{
		{"four processors", false, "", 4, nil},
		{"two processors", false, "", 2, nil},
		{"sixteen", false, "", 16, nil},
		{"one processor", false, "", 1, []string{"has 1 processor", "with 2 at the least"}},
		{"the race detector", true, "", 4, []string{"race detector"}},
		{"the race detector with one processor", true, "atomic", 1, []string{"race detector"}},
		{"the coverage", false, "atomic", 4, []string{"counters of the coverage"}},
	} {
		got := reasonToSkip(c.race, c.cover, c.processors)
		if (got == "") != (c.says == nil) {
			t.Errorf("%s: the reason to skip is %q, want one: %v", c.name, got, c.says != nil)
		}
		for _, want := range c.says {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the reason to skip is %q, want it to say %q", c.name, got, want)
			}
		}
	}
}

// The process of a test that times a frame is kept to as many processors as the application uses at the most, however often the test asks, is
// left as it is where it has no more, and has what it had again when the test ends.
func TestTheProcessOfATimedTestIsKeptToTheProcessorsOfTheApplication(t *testing.T) {
	was := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(was)
	for _, c := range []struct{ has, kept int }{{16, 4}, {8, 4}, {5, 4}, {4, 4}, {3, 3}, {2, 2}, {1, 1}} {
		runtime.GOMAXPROCS(c.has)
		t.Run(strconv.Itoa(c.has), func(t *testing.T) {
			keepProcessors(t)
			keepProcessors(t)
			if got := runtime.GOMAXPROCS(0); got != c.kept {
				t.Errorf("a test in a process of %d processors has %d, want %d", c.has, got, c.kept)
			}
		})
		if got := runtime.GOMAXPROCS(0); got != c.has {
			t.Errorf("after the test the process has %d processors, want the %d that it had", got, c.has)
		}
	}
}

// Measure paints the window that it is given and does the work of the processor, with the processors that the application uses at the most,
// which the machine that it returns says.
func TestAMachineIsMeasuredWithTheProcessorsOfTheApplication(t *testing.T) {
	was := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(was)
	for _, c := range []struct{ has, measured int }{{16, 4}, {2, 2}} {
		runtime.GOMAXPROCS(c.has)
		var m Machine
		frames, images, processors := 0, 0, 0
		t.Run(strconv.Itoa(c.has), func(t *testing.T) {
			m = Measure(t,
				func() { frames, processors = frames+1, max(processors, runtime.GOMAXPROCS(0)) },
				func() { images++; time.Sleep(time.Millisecond) })
		})
		if m.Processors != c.measured || processors != c.measured {
			t.Errorf("in a process of %d processors the frames had %d and the machine says %d, want %d", c.has, processors, m.Processors, c.measured)
		}
		if frames != Frames || images != Frames {
			t.Errorf("the window was drawn %d times and painted %d, want %d each", frames, images, Frames)
		}
		if m.Empty < time.Millisecond || m.CPU < 100*time.Microsecond {
			t.Errorf("the machine takes %v to paint a window that took a millisecond at the least, and %v to do the work", m.Empty, m.CPU)
		}
		if got := runtime.GOMAXPROCS(0); got != c.has {
			t.Errorf("after the test the process has %d processors, want the %d that it had", got, c.has)
		}
	}
}

// The budgets of a test that runs are stretched six times at the most: three for the speed of the machine, and two for the processors, as a
// test skips below MinProcessors.
func TestTheBudgetsOfATestThatRunsAreStretchedSixTimesAtTheMost(t *testing.T) {
	slowest := Machine{Empty: time.Minute, CPU: time.Minute, Processors: MinProcessors}
	if got := slowest.Stretch(); got != 6 {
		t.Errorf("the slowest machine that a test runs on stretches the budgets %.2f times, want 6", got)
	}
}

// The work that a machine is measured by draws the seventeen curves of the shape of the avatar of "java", which CPUReference was measured
// with: a shape with more curves or fewer takes another time, and the reference is to be measured with it again.
func TestTheWorkThatAMachineIsMeasuredByDrawsTheShapeThatTheReferenceWasMeasuredWith(t *testing.T) {
	if got := len(shapes.ShapeCookie4.Cubics); got != 17 {
		t.Errorf("the shape that the machine is measured by has %d curves, and the reference was measured with 17: measure CPUReference again", got)
	}
}

// maxProcessorsOf reads how many processors the application keeps its scheduler to from the source of its main.go: the constant
// maxProcessors, written out as a number. The package is main, which no test imports, so the number is read where it is written; where
// it is not a number that is written out (an expression, a variable, which a run could change) it says so, and is not guessed at.
func maxProcessorsOf(source []byte) (int, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", source, parser.SkipObjectResolution)
	if err != nil {
		return 0, err
	}
	for _, decl := range file.Decls {
		declared, ok := decl.(*ast.GenDecl)
		if !ok || declared.Tok != token.CONST {
			continue
		}
		for _, spec := range declared.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range value.Names {
				if name.Name != "maxProcessors" {
					continue
				}
				if i >= len(value.Values) {
					return 0, errors.New("the constant maxProcessors has no value")
				}
				written, ok := value.Values[i].(*ast.BasicLit)
				if !ok || written.Kind != token.INT {
					return 0, errors.New("the constant maxProcessors is not a number that is written out")
				}
				return strconv.Atoi(written.Value)
			}
		}
	}
	return 0, errors.New("there is no constant maxProcessors")
}

func TestTheCapOfTheApplicationIsReadFromItsSourceAsItIsWritten(t *testing.T) {
	for _, c := range []struct {
		name, source string
		want         int
		wantErr      bool
	}{
		{"one constant", "package main\n\nconst maxProcessors = 4\n", 4, false},
		{"another number", "package main\n\nconst maxProcessors = 8\n", 8, false},
		{"among others, in a group", "package main\n\nconst (\n\tother = 1\n\tmaxProcessors = 6\n)\n", 6, false},
		{"beside a comment", "package main\n\n// maxProcessors is the most.\nconst maxProcessors = 3 // three\n", 3, false},
		{"an expression", "package main\n\nconst maxProcessors = 2 * 2\n", 0, true},
		{"a variable, which a run can change", "package main\n\nvar maxProcessors = 4\n", 0, true},
		{"another name", "package main\n\nconst maxProcs = 4\n", 0, true},
		{"not Go", "maxProcessors = 4", 0, true},
	} {
		got, err := maxProcessorsOf([]byte(c.source))
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%s: read %d with error %v, want %d (an error: %v)", c.name, got, err, c.want, c.wantErr)
		}
	}
	// A source that keeps the application to another number than the budgets are held with is found to: this is what the test below
	// fails on, and a reader that gave the budgets' own number whatever it was given would pass it.
	if got, err := maxProcessorsOf([]byte("package main\n\nconst maxProcessors = 8\n")); err != nil || got == ProcessorsReference {
		t.Errorf("a source that keeps the application to 8 reads as %d (%v), which is the %d of the budgets", got, err, ProcessorsReference)
	}
}

// The budgets are held with as many processors as the application uses at the most: its scheduler is kept to maxProcessors in main.go
// (limitProcessors), and the frames that the budgets hold are those of a process that has no more than that. If one moved without the
// other the budgets would be held to processors that the application never runs on (the reference above the cap), or stretched for
// processors that it does use (the reference below it), which neither a person nor a runner of CI would see in a log.
func TestTheProcessorsOfTheBudgetsAreThoseThatTheApplicationIsKeptTo(t *testing.T) {
	path := filepath.Join("..", "..", "..", "main.go")
	source, err := os.ReadFile(path) //nolint:gosec // The source of the application, at the path written out above.
	if err != nil {
		t.Fatalf("%v: the application keeps its scheduler to maxProcessors there, and the budgets of the frames are held with as many processors; this test reads it where it is, so move the path with the file", err)
	}
	limit, err := maxProcessorsOf(source)
	if err != nil {
		t.Fatalf("%s: %v: the budgets of the frames are held with the processors that the application is kept to; teach this test to read it, and do not drop it", path, err)
	}
	if limit != ProcessorsReference {
		t.Errorf("the application is kept to %d processors (maxProcessors, %s) and the budgets of the frames are held with %d (ProcessorsReference, frametime): move them together", limit, path, ProcessorsReference)
	}
}
