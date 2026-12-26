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

package picture_test

// What the code of the conveyor must not do, which no picture shows until it is late: it keeps no time of its own for what it does
// by itself (what moves of itself is a function of the clock of the picture, kit.Awake, which stops it), and no two of its ambient
// movers are on one beat.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

// conveyorCalls calls visit for each call in the files of the conveyor that are not tests, with the name that it calls.
func conveyorCalls(t *testing.T, visit func(fset *token.FileSet, call *ast.CallExpr, name string)) {
	t.Helper()
	files, err := filepath.Glob("conveyor*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("the files of the conveyor are not found: %v", err)
	}
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				visit(fset, call, types.ExprString(call.Fun))
			}
			return true
		})
	}
}

// What the conveyor does by itself does not read the time: a mover that did would go on where the clock of the picture has stopped
// it, and would not be where the picture rests whatever touched it. The time that the window tells is what the frame holds (s.now),
// and the events of the element tell it to watchPointer.
func TestTheConveyorReadsNoTimeOfItsOwn(t *testing.T) {
	conveyorCalls(t, func(fset *token.FileSet, call *ast.CallExpr, name string) {
		if name == "time.Now" || name == "time.Since" || name == "time.Until" {
			t.Errorf("%s: the conveyor calls %s", fset.Position(call.Pos()), name)
		}
	})
}

// No two movers that the conveyor has of itself are on one beat: each swing of it (conveyor_motion.go) has a hertz and an offset of
// its own, as the text of the call says them, so that one that was copied for another is found, and the picture does not breathe as one.
func TestNoTwoMoversOfTheConveyorAreOnOneBeat(t *testing.T) {
	seen := map[string]token.Position{}
	calls := 0
	conveyorCalls(t, func(fset *token.FileSet, call *ast.CallExpr, name string) {
		if name != "swing" || len(call.Args) != 3 {
			return
		}
		if _, ok := call.Args[0].(*ast.SelectorExpr); !ok {
			return // the definition of swing and its tests, which call it with a name of their own
		}
		calls++
		beat := types.ExprString(call.Args[1]) + " / " + types.ExprString(call.Args[2])
		at := fset.Position(call.Pos())
		if before, ok := seen[beat]; ok {
			t.Errorf("%s: this mover is on the beat of the one at %s: %s", at, before, beat)
		}
		seen[beat] = at
	})
	if calls < 10 {
		t.Errorf("%d movers found, which are many more: the test does not look at them", calls)
	}
}
