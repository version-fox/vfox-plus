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

package runtask

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// timedInTheScript reads the tests that shared/scripts/test-mygo.sh runs a third time, without the counters of the coverage.
func timedInTheScript(t *testing.T) []string {
	t.Helper()
	script, err := os.ReadFile(filepath.Join(repositoryRoot, "shared", "scripts", "test-mygo.sh"))
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?m)^timed=\(\n((?:[ \t]+\S+\n)+)\)$`).FindSubmatch(script)
	if block == nil {
		t.Fatal("test-mygo.sh has no list `timed=( … )` of the tests that hold a frame to a time and run without the counters of the coverage")
	}
	return strings.Fields(string(block[1]))
}

// timedPackages are the packages of mygo whose tests hold the time of a frame to a budget, by their paths below mygo: the pictures, the
// pages and the controls of the desktop, and the screens of the phone. The third run of test-mygo.sh runs these, and these only.
var timedPackages = []string{"ui", "ui/pages", "ui/kit", "ui/picture", "phone/screens"}

// notFrameBudgets are the tests of those packages that read the clock and hold no frame to a time, by their names, with what they do
// with it: the third run is for the tests whose budgets the counters of the coverage break, and none of these has one.
var notFrameBudgets = map[string]string{
	"TestTheFrameOfALongLogBuildsWhatIsInView":                   "it tells the time of a frame and checks nothing of it",
	"TestTheUndoOfARemovalDoesNotKeepTheWindowWaiting":           "it holds a press to 2 s where the delay that it waits for is 3 s, a margin of seconds that no counters eat",
	"TestTheHeapOfCIsTrimmedWhileTheWindowDrawsFramesAndNotElse": "it reads the clock to end a loop of frames, and counts what the loop did",
}

// timing is what a function of the tests does about the time of a frame.
type timing struct {
	// calls are the functions that it calls by their names, with where, but for those that it declares itself (a parameter, a
	// variable), which are not the functions of the package that bear the same name.
	calls []called
	// timed are the places where it reads the time that a piece of work took: where it calls time.Since or time.Until, takes Sub of
	// a reading of the clock or from one, or takes a reading from another, runs a benchmark (testing.Benchmark), or calls
	// picture.TimedDrawings, which times the draws of the frames of a picture; skipped those where it calls frametime.Skip, which
	// skips the test where a frame cannot be held to a time; and parallel those where it calls Parallel of a test, which lets it
	// run beside another.
	timed, skipped, parallel []token.Position
}

// called is a call of a function by its name, and the place of the call.
type called struct {
	name  string
	place token.Position
}

// declaredBy is the names that the function declares in its parameters, its results and its body: the names of its closures'
// parameters, of what it defines with := or var, and of what it ranges with.
func declaredBy(function *ast.FuncDecl) map[string]bool {
	names := map[string]bool{}
	fields := func(list *ast.FieldList) {
		if list == nil {
			return
		}
		for _, field := range list.List {
			for _, name := range field.Names {
				names[name.Name] = true
			}
		}
	}
	fields(function.Type.Params)
	fields(function.Type.Results)
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncLit:
			fields(node.Type.Params)
			fields(node.Type.Results)
		case *ast.AssignStmt:
			if node.Tok == token.DEFINE {
				for _, left := range node.Lhs {
					if name, ok := left.(*ast.Ident); ok {
						names[name.Name] = true
					}
				}
			}
		case *ast.RangeStmt:
			if node.Tok == token.DEFINE {
				for _, left := range []ast.Expr{node.Key, node.Value} {
					if name, ok := left.(*ast.Ident); ok {
						names[name.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, name := range node.Names {
				names[name.Name] = true
			}
		}
		return true
	})
	return names
}

// isReading says whether an expression is a reading of the clock: time.Now(), what a method makes of one (time.Now().UnixNano(), or
// Add of it), or a name that was given one (readings, the names of a function that were).
func isReading(expression ast.Expr, readings map[string]bool) bool {
	switch expression := expression.(type) {
	case *ast.Ident:
		return readings[expression.Name]
	case *ast.ParenExpr:
		return isReading(expression.X, readings)
	case *ast.CallExpr:
		method, ok := expression.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if pkg, named := method.X.(*ast.Ident); named && pkg.Name == "time" && method.Sel.Name == "Now" {
			return true
		}
		return isReading(method.X, readings)
	}
	return false
}

// readingsOf is the names that the function gives a reading of the clock (isReading), with := or = or var, wherever in its body: a
// name that was given one anywhere is taken for one everywhere, which asks for a skip too many at worst.
func readingsOf(function *ast.FuncDecl) map[string]bool {
	readings := map[string]bool{}
	give := func(name ast.Expr, value ast.Expr) {
		if name, ok := name.(*ast.Ident); ok && name.Name != "_" && isReading(value, readings) {
			readings[name.Name] = true
		}
	}
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.AssignStmt:
			if len(node.Lhs) == len(node.Rhs) {
				for i, value := range node.Rhs {
					give(node.Lhs[i], value)
				}
			}
		case *ast.ValueSpec:
			if len(node.Names) == len(node.Values) {
				for i, value := range node.Values {
					give(node.Names[i], value)
				}
			}
		}
		return true
	})
	return readings
}

// readTiming reads what the functions of a file of tests do about the time of a frame into functions, by their names. It reads the
// functions and not the methods: a time that a test reads through a method is not seen, and the budgets are held by functions. A
// wait up to a deadline (time.Now().Add, then Before or After) times no work, and is not one of the readings that count.
func readTiming(functions map[string]*timing, set *token.FileSet, parsed *ast.File) {
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv != nil || function.Body == nil {
			continue
		}
		own, readings := declaredBy(function), readingsOf(function)
		found := &timing{}
		functions[function.Name.Name] = found
		ast.Inspect(function.Body, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.BinaryExpr:
				// A reading taken from another is what Sub is of two time.Time, for the numbers that a reading gives.
				if node.Op == token.SUB && isReading(node.X, readings) && isReading(node.Y, readings) {
					found.timed = append(found.timed, set.Position(node.Pos()))
				}
			case *ast.CallExpr:
				place := set.Position(node.Pos())
				switch callee := node.Fun.(type) {
				case *ast.Ident:
					if !own[callee.Name] {
						found.calls = append(found.calls, called{callee.Name, place})
					}
				case *ast.SelectorExpr:
					pkg, named := callee.X.(*ast.Ident)
					of := ""
					if named {
						of = pkg.Name + "." + callee.Sel.Name
					}
					switch {
					case callee.Sel.Name == "Parallel" && len(node.Args) == 0:
						found.parallel = append(found.parallel, place)
					case of == "frametime.Skip":
						found.skipped = append(found.skipped, place)
					case of == "time.Since", of == "time.Until", of == "testing.Benchmark", of == "picture.TimedDrawings":
						found.timed = append(found.timed, place)
					case callee.Sel.Name == "Sub" && len(node.Args) == 1 && (isReading(callee.X, readings) || isReading(node.Args[0], readings)):
						found.timed = append(found.timed, place)
					}
				}
			}
			return true
		})
	}
}

// timedGroup is the functions of the tests of a package, by their names: those of the package itself, or those of its external test
// package, which are two sets of names that do not call one another.
type timedGroup struct {
	place     string // Where they are: the package below mygo, and its external test package where they are that.
	functions map[string]*timing
}

// timingOfThePackages reads the functions of the tests of the packages below the root, those that go test runs on a runner of CI (the
// files that the constraints of the build let in), group by group.
func timingOfThePackages(t *testing.T, root string, packages []string) []timedGroup {
	t.Helper()
	runner := runnerContext()
	var groups []timedGroup
	for _, pkg := range packages {
		directory := filepath.Join(root, filepath.FromSlash(pkg))
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		set := token.NewFileSet()
		byPackage := map[string]map[string]*timing{}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			matches, err := runner.MatchFile(directory, entry.Name())
			if err != nil {
				t.Fatal(err)
			}
			if !matches {
				continue
			}
			parsed, err := parser.ParseFile(set, filepath.Join(directory, entry.Name()), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			if byPackage[parsed.Name.Name] == nil {
				byPackage[parsed.Name.Name] = map[string]*timing{}
			}
			readTiming(byPackage[parsed.Name.Name], set, parsed)
		}
		for _, name := range slices.Sorted(maps.Keys(byPackage)) {
			place := pkg
			if strings.HasSuffix(name, "_test") {
				place += " (" + name + ")"
			}
			groups = append(groups, timedGroup{place, byPackage[name]})
		}
	}
	return groups
}

// where says the place of a call as a person looks for it: the file and the line.
func where(place token.Position) string {
	return fmt.Sprintf("%s:%d", filepath.Base(place.Filename), place.Line)
}

// firstOf is the place that comes first in the source, of the places of one file.
func firstOf(places []token.Position) token.Position {
	return slices.MinFunc(places, func(a, b token.Position) int { return a.Offset - b.Offset })
}

// reachingOf says which of the functions of a package reach a time: those that read one themselves, and those that call a function that
// does, through however many.
func reachingOf(functions map[string]*timing) map[string]bool {
	reaches := map[string]bool{}
	for name, function := range functions {
		if len(function.timed) > 0 {
			reaches[name] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for name, function := range functions {
			if !reaches[name] && slices.ContainsFunc(function.calls, func(call called) bool { return reaches[call.name] }) {
				reaches[name], changed = true, true
			}
		}
	}
	return reaches
}

// problemsOfTiming says what is wrong with the tests that read the time of a frame and with the list of those that run without the
// counters of the coverage: a test that reaches a time (its own, or a function's that reads one, through however many) and does not call
// frametime.Skip before it, or calls Parallel, one that is not on the list, a name on the list that is no such test, and a test that is let
// off (exempt) and reads no clock. What a test reads through a function that it declares itself, or a method, it does not reach.
func problemsOfTiming(groups []timedGroup, listed []string, exempt map[string]string) []string {
	var problems []string
	measuring, reading := map[string]bool{}, map[string]bool{}
	for _, group := range groups {
		reaches := reachingOf(group.functions)
		for _, name := range slices.Sorted(maps.Keys(group.functions)) {
			if !reaches[name] || !isTestName(name) {
				continue
			}
			reading[name] = true
			if _, letOff := exempt[name]; letOff {
				continue
			}
			measuring[name] = true
			function := group.functions[name]
			// The skip comes before every call that reads a time, in the source of the test: the first statement of it, or after what it
			// does first (t.Helper()), but before the first frame is drawn and timed. What it calls that reads a time is its own call of
			// time.Since or of picture.TimedDrawings, and a call of a function that reaches one, which skips first, as measure does, and
			// is no skip of the test's own: the skip that a helper makes is there for the helper, and the test is held to its own.
			times := slices.Clone(function.timed)
			for _, call := range function.calls {
				if reaches[call.name] && call.name != name {
					times = append(times, call.place)
				}
			}
			first := firstOf(times)
			switch {
			case len(function.skipped) == 0:
				problems = append(problems, fmt.Sprintf("%s (%s) reads the time of a frame (%s) and does not call frametime.Skip: the unit tests of CI, "+
					"which count the coverage, would hold its frames to the budgets they were not set for", name, group.place, where(first)))
			case first.Offset < firstOf(function.skipped).Offset:
				problems = append(problems, fmt.Sprintf("%s (%s) calls frametime.Skip (%s) after a call that reads the time of a frame (%s): the skip is "+
					"what comes first, or the frames are drawn and timed under the counters of the coverage before the test skips", name, group.place,
					where(firstOf(function.skipped)), where(first)))
			}
			if len(function.parallel) > 0 {
				problems = append(problems, fmt.Sprintf("%s (%s) calls Parallel (%s): a test that holds a frame to a time runs alone, in a package that runs "+
					"alone, and one beside it would be timed with it on the same cores", name, group.place, where(firstOf(function.parallel))))
			}
		}
	}
	if len(measuring) == 0 {
		problems = append(problems, "no test of the packages reads the time of a frame (time.Since, Sub of a reading of the clock, picture.TimedDrawings and the like) any more: update this test, and the list timed of test-mygo.sh")
	}
	for _, name := range slices.Sorted(maps.Keys(measuring)) {
		if !slices.Contains(listed, name) {
			problems = append(problems, fmt.Sprintf("%s reads the time of a frame, and skips under the counters of the coverage: add it to the list timed in shared/scripts/test-mygo.sh, which runs it without them", name))
		}
	}
	for _, name := range listed {
		if !measuring[name] {
			problems = append(problems, fmt.Sprintf("%s is on the list timed in shared/scripts/test-mygo.sh, and is no test of the packages that reads the time of a frame: take it off the list", name))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(exempt)) {
		if !reading[name] {
			problems = append(problems, fmt.Sprintf("%s is let off in notFrameBudgets (%s), and is no test that reads the clock: take it out", name, exempt[name]))
		}
	}
	return problems
}

// A test that holds a frame to a time skips under the counters of the coverage, which make the code that is drawn dearer than the
// painting of the window around it (the budgets stretch with the painting, and cannot tell), so that the unit tests of CI, which
// count, would hold it to nothing: shared/scripts/test-mygo.sh runs the tests of the list again without the counters, a package at a
// time. A test of timedPackages that reads the time of a frame, through however many functions, is on the list; a name on it is one of
// them; and each such test calls frametime.Skip first, which is what skips: before any call of its own that reads a time, or of a
// function's that does, in the order of its source (the skip that follows the timing skips after the frames were drawn and timed). The
// packages that the third run runs are those that are read.
func TestTheTestsThatHoldAFrameToATimeRunWithoutTheCoverage(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(repositoryRoot, "shared", "scripts", "test-mygo.sh"))
	if err != nil {
		t.Fatal(err)
	}
	listed := timedInTheScript(t)
	_, ran, err := thirdRunOf(string(script), listed)
	if err != nil {
		t.Fatalf("test-mygo.sh: %v", err)
	}
	if !slices.Equal(slices.Sorted(slices.Values(ran)), slices.Sorted(slices.Values(timedPackages))) {
		t.Errorf("the third run of test-mygo.sh runs %v, and the tests that hold a frame to a time are read in %v (timedPackages): they are one list", ran, timedPackages)
	}
	groups := timingOfThePackages(t, filepath.Join(repositoryRoot, "mygo"), timedPackages)
	for _, problem := range problemsOfTiming(groups, listed, notFrameBudgets) {
		t.Error(problem)
	}
}

// timingSnippet is the head of a file of tests that the snippets below go on from: measure, which skips first and reads the time of a
// frame second, as the helpers of the budgets do, and sinceStart, which reads a time and skips nothing.
const timingSnippet = `package picture_test

import (
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

func measure(t *testing.T) {
	t.Helper()
	frametime.Skip(t)
	_ = picture.TimedDrawings(t)
}

func sinceStart() time.Duration { return time.Since(time.Time{}) }

`

// snippetProblems is what the rule says of a file that is the head of the snippets and the source after it, with the names of the tests
// that are on the list and of those that are let off.
func snippetProblems(t *testing.T, source string, listed []string, exempt map[string]string) []string {
	t.Helper()
	set := token.NewFileSet()
	parsed, err := parser.ParseFile(set, "snippet_test.go", timingSnippet+source+"\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	functions := map[string]*timing{}
	readTiming(functions, set, parsed)
	return problemsOfTiming([]timedGroup{{"snippet", functions}}, listed, exempt)
}

// The rule reads the order of the calls as well as that there is one: a test that reads the time of a frame and calls frametime.Skip
// after it is reported, as is one that does it after a call of a function that reads a time, and a test that skips first, with what a
// test does first before it, is not. The skip of a function that a test calls is not the test's own, so that a test that calls no more
// than measure, which skips first, is reported as well, and so is a test that lets itself run beside another.
func TestATestThatReadsTheTimeOfAFrameBeforeItCallsSkipIsReported(t *testing.T) {
	// The tests below read the time on the line after their first and skip on the one after that: these are the lines that the report
	// names.
	first := strings.Count(timingSnippet, "\n") + 1
	late := fmt.Sprintf("TestA (snippet) calls frametime.Skip (snippet_test.go:%d) after a call that reads the time of a frame (snippet_test.go:%d)", first+2, first+1)
	never := "TestA (snippet) reads the time of a frame (snippet_test.go:%d) and does not call frametime.Skip"
	for _, c := range []struct {
		name, test string
		unlisted   bool   // The test is not on the list.
		want       string // What the report says of the test, or "" for none.
	}{
		{"it skips first", `func TestA(t *testing.T) {
	frametime.Skip(t)
	drawn := picture.TimedDrawings(t)
	_ = drawn
}`, false, ""},
		{"it skips first and reads the clock", `func TestA(t *testing.T) {
	frametime.Skip(t)
	_ = time.Since(time.Time{})
}`, false, ""},
		{"it skips after what is no timing", `func TestA(t *testing.T) {
	t.Helper()
	frametime.Skip(t)
	_ = picture.TimedDrawings(t)
}`, false, ""},
		{"it skips before the function that reads a time", `func TestA(t *testing.T) {
	frametime.Skip(t)
	measure(t)
	_ = sinceStart()
}`, false, ""},
		{"it reads the time in a closure that it makes after it skips", `func TestA(t *testing.T) {
	frametime.Skip(t)
	took := func() time.Duration { return time.Since(time.Time{}) }
	_ = took()
}`, false, ""},
		{"it times first and skips second", `func TestA(t *testing.T) {
	drawn := picture.TimedDrawings(t)
	frametime.Skip(t)
	_ = drawn
}`, false, late},
		{"it times by a function first and skips second", `func TestA(t *testing.T) {
	measure(t)
	frametime.Skip(t)
}`, false, late},
		{"it times by the clock first and skips second", `func TestA(t *testing.T) {
	_ = sinceStart()
	frametime.Skip(t)
}`, false, late},
		{"it skips second where it skips twice", `func TestA(t *testing.T) {
	measure(t)
	frametime.Skip(t)
	frametime.Skip(t)
}`, false, late},
		{"it skips in a closure that comes after", `func TestA(t *testing.T) {
	_ = picture.TimedDrawings(t)
	func() { frametime.Skip(t) }()
}`, false, late},
		{"it never skips", `func TestA(t *testing.T) { _ = picture.TimedDrawings(t) }`, false, fmt.Sprintf(never, first)},
		{"it reads the clock and never skips", `func TestA(t *testing.T) { _ = time.Since(time.Time{}) }`, false, fmt.Sprintf(never, first)},
		{"it times by Sub of the clock and never skips", `func TestA(t *testing.T) {
	var start time.Time
	_ = time.Now().Sub(start)
}`, false, fmt.Sprintf(never, first+2)},
		{"it times by Sub of two readings and never skips", `func TestA(t *testing.T) {
	start := time.Now()
	var end time.Time
	end = time.Now()
	_ = end.Sub(start)
}`, false, fmt.Sprintf(never, first+4)},
		{"it times by Sub from a reading and never skips", `func TestA(t *testing.T) {
	var start = time.Now()
	var end time.Time
	_ = end.Sub(start)
}`, false, fmt.Sprintf(never, first+3)},
		{"it times by one reading taken from another and never skips", `func TestA(t *testing.T) {
	start := time.Now().UnixNano()
	_ = (time.Now().UnixNano()) - start
}`, false, fmt.Sprintf(never, first+2)},
		{"it times by Until and never skips", `func TestA(t *testing.T) { _ = time.Until(time.Time{}) }`, false, fmt.Sprintf(never, first)},
		{"it runs a benchmark and never skips", `func TestA(t *testing.T) { _ = testing.Benchmark(func(b *testing.B) {}) }`, false, fmt.Sprintf(never, first)},
		{"it waits up to a deadline and times nothing", `func TestA(t *testing.T) {
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
	}
	_ = time.Now().UnixNano() - 1
}`, true, ""},
		{"it takes one time of its model from another", `func TestA(t *testing.T) {
	since := time.Unix(2000, 0)
	_ = since.Add(time.Second).Sub(since)
	_ = fs.Sub(nil, "icons")
}`, true, ""},
		{"it calls a function that skips, which is no skip of its own", `func TestA(t *testing.T) { measure(t) }`, false, fmt.Sprintf(never, first)},
		{"it calls a function that reads the clock and never skips", `func TestA(t *testing.T) { _ = sinceStart() }`, false, fmt.Sprintf(never, first)},
		{"it reads the clock in a closure and never skips", `func TestA(t *testing.T) {
	took := func() time.Duration { return time.Since(time.Time{}) }
	_ = took()
}`, false, fmt.Sprintf(never, first+1)},
		{"it lets itself run beside another", `func TestA(t *testing.T) {
	frametime.Skip(t)
	t.Parallel()
	_ = sinceStart()
}`, false, "TestA (snippet) calls Parallel (snippet_test.go:" + fmt.Sprint(first+2) + ")"},
		{"it lets a subtest run beside another", `func TestA(t *testing.T) {
	frametime.Skip(t)
	t.Run("a", func(t *testing.T) {
		t.Parallel()
		_ = sinceStart()
	})
}`, false, "calls Parallel"},
		{"it is not on the list", `func TestA(t *testing.T) {
	frametime.Skip(t)
	_ = sinceStart()
}`, true, "TestA reads the time of a frame, and skips under the counters of the coverage: add it to the list timed"},
		{"it declares the function that it calls", `func TestA(t *testing.T) {
	sinceStart := func() {}
	sinceStart()
}`, true, ""},
		{"it reads no time", `func TestA(t *testing.T) { t.Helper() }`, true, ""},
		{"it is a function and no test", `func helperA(t *testing.T) { _ = sinceStart() }`, true, ""},
		{"it is on the list and reads no time", `func TestA(t *testing.T) { t.Helper() }`, false,
			"TestA is on the list timed in shared/scripts/test-mygo.sh, and is no test of the packages that reads the time of a frame: take it off the list"},
	} {
		t.Run(c.name, func(t *testing.T) {
			listed := []string{"TestA"}
			if c.unlisted {
				listed = nil
			}
			problems := snippetProblems(t, c.test, listed, nil)
			// The snippets that read no time at all are told so, and say nothing else: the report of a rule that nothing measures is
			// the same one for each of them.
			problems = slices.DeleteFunc(problems, func(problem string) bool { return strings.HasPrefix(problem, "no test of the packages reads the time") })
			switch {
			case c.want == "" && len(problems) > 0:
				t.Errorf("the rule reports %q of a test that is as it should be", problems)
			case c.want != "" && (len(problems) != 1 || !strings.Contains(problems[0], c.want)):
				t.Errorf("the rule reports %q, want one report that says %q", problems, c.want)
			}
		})
	}
}

// A test that is let off (notFrameBudgets) reads the clock and is held to neither the skip nor the list, and a test that is let off and
// reads no clock, or is on the list, is reported: the exemptions do not outlive what they were written for.
func TestATestThatIsLetOffIsHeldToNeitherTheSkipNorTheList(t *testing.T) {
	const reads = `func TestA(t *testing.T) { _ = sinceStart() }`
	exempt := map[string]string{"TestA": "it tells a time and checks nothing"}
	// Another test reads a time, so that the rule has something to measure: TestB skips, and is on the list.
	const measuring = "\nfunc TestB(t *testing.T) {\n\tframetime.Skip(t)\n\t_ = sinceStart()\n}"
	for _, c := range []struct {
		name, test string
		listed     []string
		want       string // What the report says, or "" for none.
	}{
		{"it reads the clock and is let off", reads, []string{"TestB"}, ""},
		{"it reads no clock and is let off", `func TestA(t *testing.T) { t.Helper() }`, []string{"TestB"}, "TestA is let off in notFrameBudgets (it tells a time and checks nothing), and is no test that reads the clock: take it out"},
		{"it is let off and on the list", reads, []string{"TestA", "TestB"}, "TestA is on the list timed in shared/scripts/test-mygo.sh, and is no test of the packages that reads the time of a frame"},
	} {
		t.Run(c.name, func(t *testing.T) {
			problems := snippetProblems(t, c.test+measuring, c.listed, exempt)
			switch {
			case c.want == "" && len(problems) > 0:
				t.Errorf("the rule reports %q of a test that is let off for what it does", problems)
			case c.want != "" && (len(problems) != 1 || !strings.Contains(problems[0], c.want)):
				t.Errorf("the rule reports %q, want one report that says %q", problems, c.want)
			}
		})
	}
}

// The files of the packages are read as go test reads them on a runner of Linux: a test that reads the time of a frame in a tree of
// packages, and is on no list, is found in the package and in its external test package, and the file for another system is not read. The
// tree is a stand-in for mygo, so that the reading is held by what it finds and not by what mygo holds.
func TestATestThatTimesAFrameInAPackageThatIsReadIsFound(t *testing.T) {
	root := t.TempDir()
	write := func(file, source string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A frame that is timed and never skips, in the package; another in its external test package, which has a test of the same name
	// as that of the package, so that the two sets of names are told apart; one in a file for another system, which no runner of Linux
	// reads; and one that does as it should.
	write("ui/frames_test.go", "package ui\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestTheFramesAreFast(t *testing.T) { _ = time.Since(time.Time{}) }\n")
	write("ui/frames_external_test.go", "package ui_test\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestTheFramesAreFast(t *testing.T) { _ = time.Since(time.Time{}) }\n"+
		"\nfunc TestTheFramesAreFaster(t *testing.T) { _ = time.Since(time.Time{}) }\n")
	write("ui/frames_windows_test.go", "package ui\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestTheFramesOfWindowsAreFast(t *testing.T) { _ = time.Since(time.Time{}) }\n")
	write("ui/pages/kept_test.go", "package pages\n\nimport (\n\t\"testing\"\n\t\"time\"\n\n\t\"github.com/version-fox/vfox-plus/mygo/internal/testsupport/frametime\"\n)\n\n"+
		"func TestTheFramesOfAPageAreKept(t *testing.T) {\n\tframetime.Skip(t)\n\t_ = time.Since(time.Time{})\n}\n")
	groups := timingOfThePackages(t, root, []string{"ui", "ui/pages"})
	var places []string
	for _, group := range groups {
		places = append(places, group.place)
	}
	if want := []string{"ui", "ui (ui_test)", "ui/pages"}; !slices.Equal(places, want) {
		t.Fatalf("the reading finds the packages %v, want %v", places, want)
	}
	problems := strings.Join(problemsOfTiming(groups, []string{"TestTheFramesOfAPageAreKept"}, nil), "\n")
	for _, want := range []string{
		"TestTheFramesAreFast (ui) reads the time of a frame (frames_test.go:",
		"TestTheFramesAreFast (ui (ui_test)) reads the time of a frame (frames_external_test.go:",
		"TestTheFramesAreFaster (ui (ui_test)) reads the time of a frame",
		"TestTheFramesAreFast reads the time of a frame, and skips under the counters of the coverage: add it to the list timed",
	} {
		if !strings.Contains(problems, want) {
			t.Errorf("the rule does not report %q of the tree; it reports:\n%s", want, problems)
		}
	}
	if strings.Contains(problems, "Windows") || strings.Contains(problems, "TheFramesOfAPageAreKept") {
		t.Errorf("the rule reports a test of a file for another system, or one that is as it should be:\n%s", problems)
	}
}
