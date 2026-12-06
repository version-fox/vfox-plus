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

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp/syntax"
	"strconv"
	"strings"
	"testing"
)

// maxStartPatternInstructions is the most instructions that the program of a pattern may
// have when a package builds it as it starts. Every start of the app builds the patterns
// that the packages keep in variables and keeps their programs in its heap, whether or not it
// reaches the code that uses them (docs/en/dev/memory.md, "What a start holds"). The pattern
// of a pairing token of up to 128 characters took more than 250 instructions, about 40 KB of
// the heap and 116 KB of allocations at every start, for a function that a pairing calls twice.
const maxStartPatternInstructions = 128

// TestNoPatternThatTheStartBuildsIsLarge reads the code of the phone app with the parser,
// compiles every pattern that a variable of a package is given as a literal, and fails for
// a program of more than maxStartPatternInstructions instructions. Such a pattern is written
// as the code that it stands for, or built when it is first used.
func TestNoPatternThatTheStartBuildsIsLarge(t *testing.T) {
	checked := 0
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "dist", ".mygo", "resources", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			ast.Inspect(gen, func(node ast.Node) bool {
				if _, lazy := node.(*ast.FuncLit); lazy {
					return false // built when the function runs, not as the package starts
				}
				pattern, ok := patternLiteral(node)
				if !ok {
					return true
				}
				checked++
				program, err := compilePattern(pattern)
				if err != nil {
					t.Errorf("%s: the pattern %q: %v", fset.Position(node.Pos()), pattern, err)
				} else if n := len(program.Inst); n > maxStartPatternInstructions {
					t.Errorf("%s: the pattern %q has a program of %d instructions, more than the %d that a package may build as it starts",
						fset.Position(node.Pos()), pattern, n, maxStartPatternInstructions)
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no pattern of a package was found: the scan is looking in the wrong place")
	}
}

// patternLiteral returns the pattern of a call of regexp.MustCompile or regexp.Compile with a
// string literal, and whether node is such a call.
func patternLiteral(node ast.Node) (string, bool) {
	call, ok := node.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return "", false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || (selector.Sel.Name != "MustCompile" && selector.Sel.Name != "Compile") {
		return "", false
	}
	if pkg, ok := selector.X.(*ast.Ident); !ok || pkg.Name != "regexp" {
		return "", false
	}
	literal, ok := call.Args[0].(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	pattern, err := strconv.Unquote(literal.Value)
	if err != nil {
		return "", false
	}
	return pattern, true
}

// compilePattern builds the program that regexp.Compile builds for pattern.
func compilePattern(pattern string) (*syntax.Prog, error) {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil, err
	}
	return syntax.Compile(parsed.Simplify())
}

// The guard counts what the compiler counts: the pattern that it replaced is far above the
// bound, and the patterns that the app keeps are far below it.
func TestThePatternGuardCountsTheInstructionsOfAProgram(t *testing.T) {
	large, err := compilePattern(`^[A-Za-z0-9_-]{1,128}$`)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(large.Inst); n <= maxStartPatternInstructions {
		t.Errorf("the pattern of a token of up to 128 characters has %d instructions, want more than %d", n, maxStartPatternInstructions)
	}
	small, err := compilePattern(`(?i)^https?://github\.com/([^/?#]+)/([^/?#]+)`)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(small.Inst); n >= maxStartPatternInstructions {
		t.Errorf("the pattern of a GitHub address has %d instructions, want fewer than %d", n, maxStartPatternInstructions)
	}
}
