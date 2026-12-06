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
	"strings"
	"testing"
)

// repositoryRoot is the root of the repository, from the directory of this package.
var repositoryRoot = filepath.Join("..", "..", "..", "..")

// exemptFromTheRaceDetector reads the packages that shared/scripts/test-mygo.sh runs without the race detector.
func exemptFromTheRaceDetector(t *testing.T) []string {
	t.Helper()
	script, err := os.ReadFile(filepath.Join(repositoryRoot, "shared", "scripts", "test-mygo.sh"))
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?m)^exempt=\(\n((?:[ \t]+\S+\n)+)\)$`).FindSubmatch(script)
	if block == nil {
		t.Fatal("test-mygo.sh has no list `exempt=( … )` of the packages that run without the race detector")
	}
	return strings.Fields(string(block[1]))
}

// The race detector finds races between goroutines, and the packages that run without it are those that start none: a
// package that starts one is taken off the list, so that its tests are checked. The list is in shared/scripts/test-mygo.sh,
// which the job unit of mygo.yml and the check of the sandbox both run.
func TestThePackagesWithoutTheRaceDetectorStartNoGoroutine(t *testing.T) {
	packages := exemptFromTheRaceDetector(t)
	if len(packages) == 0 {
		t.Fatal("the list of the packages without the race detector is empty: delete it from test-mygo.sh, then")
	}
	for _, path := range packages {
		directory := filepath.Join(repositoryRoot, "mygo", filepath.FromSlash(path))
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Errorf("%s is on the list of the packages without the race detector, and is not a directory of mygo: %v", path, err)
			continue
		}
		files := 0
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			files++
			set := token.NewFileSet()
			parsed, err := parser.ParseFile(set, filepath.Join(directory, entry.Name()), nil, 0)
			if err != nil {
				t.Errorf("%s: %v", path, err)
				continue
			}
			ast.Inspect(parsed, func(node ast.Node) bool {
				if statement, ok := node.(*ast.GoStmt); ok {
					t.Errorf("%s starts a goroutine (%s): its tests need the race detector, so take %s off the list in shared/scripts/test-mygo.sh",
						path, set.Position(statement.Go), path)
				}
				return true
			})
		}
		if files == 0 {
			t.Errorf("%s is on the list of the packages without the race detector, and has no Go file", path)
		}
	}
}
