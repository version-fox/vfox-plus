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
	"go/ast"
	"go/parser"
	"go/token"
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

// timing is what a function of the tests of the pictures does about the time of a frame.
type timing struct {
	// calls are the functions that it calls by their names, but for those that it declares itself (a parameter, a variable), which
	// are not the functions of the package that bear the same name.
	calls []string
	// times says that it calls picture.TimedDrawings, which times the draws of the frames of a picture, and skips that it calls
	// timedFrames (budget_test.go) as well, which skips the test where a frame cannot be held to a time.
	times, skips bool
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

// timingOfThePictures reads the functions of the tests of ui/picture, those of its external test package, which is where the
// budgets are, by their names.
func timingOfThePictures(t *testing.T) map[string]*timing {
	t.Helper()
	directory := filepath.Join(repositoryRoot, "mygo", "ui", "picture")
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	functions := map[string]*timing{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, entry.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Name.Name != "picture_test" {
			continue
		}
		for _, declaration := range parsed.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || function.Body == nil {
				continue
			}
			own := declaredBy(function)
			found := &timing{}
			functions[function.Name.Name] = found
			ast.Inspect(function.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch callee := call.Fun.(type) {
				case *ast.Ident:
					if callee.Name == "timedFrames" {
						found.skips = true
					}
					if !own[callee.Name] {
						found.calls = append(found.calls, callee.Name)
					}
				case *ast.SelectorExpr:
					if pkg, ok := callee.X.(*ast.Ident); ok && pkg.Name == "picture" && callee.Sel.Name == "TimedDrawings" {
						found.times = true
					}
				}
				return true
			})
		}
	}
	return functions
}

// A test that holds a frame to a time skips under the counters of the coverage, which make the draw of a picture dearer than the
// painting of the window around it (the budgets stretch with the painting, and cannot tell), so that the unit tests of CI, which
// count, would hold it to nothing: shared/scripts/test-mygo.sh runs the tests of the list again without the counters. A test of the
// pictures that times a frame, through however many functions, is on the list; a name on it is one of them; and each function that
// times the draws of a picture calls timedFrames first, which is what skips.
func TestTheTestsThatHoldAFrameToATimeRunWithoutTheCoverage(t *testing.T) {
	listed := timedInTheScript(t)
	functions := timingOfThePictures(t)

	reaches := map[string]bool{}
	for name, function := range functions {
		if function.times {
			reaches[name] = true
			if !function.skips {
				t.Errorf("%s times the draws of a picture and does not call timedFrames (budget_test.go) first: the unit tests of CI, which count the coverage, hold its frames to the budgets they were not set for", name)
			}
		}
	}
	if len(reaches) == 0 {
		t.Fatal("no function of the tests of ui/picture times the draws of a picture (picture.TimedDrawings) any more: update this test, and the list timed of test-mygo.sh")
	}
	for changed := true; changed; {
		changed = false
		for name, function := range functions {
			if !reaches[name] && slices.ContainsFunc(function.calls, func(called string) bool { return reaches[called] }) {
				reaches[name], changed = true, true
			}
		}
	}

	var measuring []string
	for name := range reaches {
		if strings.HasPrefix(name, "Test") {
			measuring = append(measuring, name)
		}
	}
	slices.Sort(measuring)
	for _, name := range measuring {
		if !slices.Contains(listed, name) {
			t.Errorf("%s times the frames of a picture, and skips under the counters of the coverage: add it to the list timed in shared/scripts/test-mygo.sh, which runs it without them", name)
		}
	}
	for _, name := range listed {
		if !slices.Contains(measuring, name) {
			t.Errorf("%s is on the list timed in shared/scripts/test-mygo.sh, and is no test of ui/picture that times the frames of a picture: take it off the list", name)
		}
	}
}
