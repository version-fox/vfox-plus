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

// Package runtask runs one task inside a sandbox container of the mygo
// implementation, replacing mygo/sandbox/run-task.sh and
// shared/sandbox/task-lib.sh.
//
// The steps mirror the jobs of .github/workflows/mygo.yml; keep them in sync.
//
// The repository is mounted read-only at /src and the results directory at
// /out. A task works on a private copy of the repository as the
// unprivileged user tester, so the only thing that reaches the host is what
// it copies to /out.
package runtask

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// uiTests are the names of the top-level tests of mygo/ui, read from its test files, whatever their build tags are.
func uiTests(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repositoryRoot, "mygo", "ui", "*_test.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the test files of mygo/ui: %v, %v", files, err)
	}
	var names []string
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil && strings.HasPrefix(function.Name.Name, "Test") {
				names = append(names, function.Name.Name)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// A group of the census runs tests of mygo/ui, as `go test -run` takes the pattern, and a pattern that matches none passes without
// a screen: renaming TestTheScreensAreWithinTheBudgets would leave `vfxtool sandbox census` and the jobs of the census green without
// one. The names are read from the test files, so that a rename that the groups do not follow is what fails.
func TestEveryGroupOfTheCensusNamesTestsThatExist(t *testing.T) {
	tests := uiTests(t)
	for _, group := range CensusGroups {
		top, _, _ := strings.Cut(censusTests[group], "/")
		for _, alternative := range strings.Split(top, "|") {
			pattern := regexp.MustCompile(alternative)
			if !slices.ContainsFunc(tests, pattern.MatchString) {
				t.Errorf("the group %s runs %q, which matches no test of mygo/ui: it would pass without a screen", group, alternative)
			}
		}
	}
}

// TestTheCensusGroupsTakeEachScreenOnce holds the groups of the census to the tests of the census: each top-level test is in some
// group, and each window of the sweep (its scales, in English and in Chinese) is in exactly one of the two groups that take the sweep.
// The tests of the census are those of mygo/ui whose names begin with TestTheScreensAreWithinTheBudgets, which are read from its files.
func TestTheCensusGroupsTakeEachScreenOnce(t *testing.T) {
	// The patterns are matched as go test matches -run: the part before the slash against the top-level test, the part after it
	// against the subtest, and a pattern without a part after the slash takes every subtest of the test.
	type matcher struct{ top, sub *regexp.Regexp }
	matchers := map[string]matcher{}
	for _, group := range CensusGroups {
		top, sub, _ := strings.Cut(censusTests[group], "/")
		m := matcher{top: regexp.MustCompile(top)}
		if sub != "" {
			m.sub = regexp.MustCompile(sub)
		}
		matchers[group] = m
	}
	groupsOf := func(name string) []string {
		test, subtest, hasSub := strings.Cut(name, "/")
		var groups []string
		for _, group := range CensusGroups {
			m := matchers[group]
			if !m.top.MatchString(test) {
				continue
			}
			if m.sub == nil || (hasSub && m.sub.MatchString(subtest)) {
				groups = append(groups, group)
			}
		}
		return groups
	}
	// Two of the tests of the family are no test of a whole group: the sweep, of which a group takes the windows, as below, and the test of the
	// measuring of the text, which draws no screen of the census.
	notAGroup := map[string]bool{
		"TestTheScreensAreWithinTheBudgetsAtEverySizeOfText":   true,
		"TestTheScreensAreWithinTheBudgetsMeasureWhatTheyDraw": true,
	}
	taken := 0
	for _, name := range uiTests(t) {
		if !strings.HasPrefix(name, "TestTheScreensAreWithinTheBudgets") || notAGroup[name] {
			continue
		}
		taken++
		if len(groupsOf(name)) == 0 {
			t.Errorf("no group of the census takes %s", name)
		}
	}
	if taken < 4 {
		t.Errorf("%d tests of the census are in mygo/ui, where the groups take four: has the prefix of their names changed?", taken)
	}
	for _, window := range []string{"narrow", "compact", "medium", "wide"} {
		for _, scale := range []int{115, 130, 150, 175} {
			for _, suffix := range []string{"", "-zh"} {
				name := fmt.Sprintf("TestTheScreensAreWithinTheBudgetsAtEverySizeOfText/home.%s-%d%s", window, scale, suffix)
				if got := groupsOf(name); len(got) != 1 {
					t.Errorf("%s is taken by %v, want exactly one group", name, got)
				}
			}
		}
	}
}
