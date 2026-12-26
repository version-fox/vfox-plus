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

package chrometest

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// recorder is the testing.TB that a test of this package gives Require, and that notes how the test that it stands for ended, as it ends:
// Fatalf and Skipf stop the goroutine that calls them. It has the methods that Require calls and no others: a call of another is a nil
// pointer, which says that Require does more than these tests know of.
type recorder struct {
	testing.TB
	fatal, skip string
}

func (r *recorder) Helper() {}

func (r *recorder) Fatalf(format string, args ...any) {
	r.fatal = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func (r *recorder) Skipf(format string, args ...any) {
	r.skip = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// require runs Require on a recorder, in a goroutine of its own, as the test that the recorder stands for runs, and returns what it
// returned (nothing, where the test ended) and the recorder.
func require(find func(string) (string, error)) (binary string, ended *recorder) {
	ended = &recorder{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		binary = Require(ended, find)
	}()
	<-done
	return binary, ended
}

// found is a Chrome that is where find looks, and none is where it does not.
func found(string) (string, error) { return "/opt/chrome/chrome", nil }

var errNone = errors.New("no Chrome found (set -chrome or CHROME_BIN)")

func none(string) (string, error) { return "", errNone }

// A Chrome that is there is the one that the test drives, whether or not the run says that it has one.
func TestRequireReturnsTheChromeThatIsThere(t *testing.T) {
	for _, value := range []string{"", "1"} {
		t.Setenv(RequireVariable, value)
		binary, ended := require(found)
		if binary != "/opt/chrome/chrome" || ended.fatal != "" || ended.skip != "" {
			t.Errorf("%s=%q: Require returned %q, and the test fatal %q, skipped %q, want the Chrome and the test to go on",
				RequireVariable, value, binary, ended.fatal, ended.skip)
		}
	}
}

// Where there is no Chrome and the run does not say that it has one, the test is skipped, with what to set.
func TestRequireSkipsTheTestWhereThereIsNoChromeAndTheRunDoesNotSayThatItHasOne(t *testing.T) {
	// Only "1" says it: a value that another tool would take for yes does not, so that what the step of CI sets is read as written.
	for _, value := range []string{"", "0", "true", "yes", "11"} {
		t.Run(strconv.Quote(value), func(t *testing.T) {
			t.Setenv(RequireVariable, value)
			binary, ended := require(none)
			if binary != "" || ended.fatal != "" || !strings.Contains(ended.skip, "CHROME_BIN") || !strings.Contains(ended.skip, RequireVariable) {
				t.Errorf("Require returned %q, and the test fatal %q, skipped %q, want it skipped, with CHROME_BIN and %s in what it says", binary, ended.fatal, ended.skip, RequireVariable)
			}
		})
	}
}

// Where there is no Chrome and the run says that it has one, the test fails, and says why a skip would not do.
func TestRequireFailsTheTestWhereThereIsNoChromeAndTheRunSaysThatItHasOne(t *testing.T) {
	t.Setenv(RequireVariable, "1")
	binary, ended := require(none)
	if binary != "" || ended.skip != "" {
		t.Errorf("Require returned %q and the test skipped %q, want it to fail", binary, ended.skip)
	}
	for _, want := range []string{RequireVariable, errNone.Error()} {
		if !strings.Contains(ended.fatal, want) {
			t.Errorf("the test failed with %q, want it to say %q", ended.fatal, want)
		}
	}
}

// Require looks for the Chrome that CHROME_BIN and PATH give, once: a test that drives a Chrome that it names has none to skip for.
func TestRequireLooksForTheChromeThatTheEnvironmentGivesOnce(t *testing.T) {
	var asked []string
	require(func(named string) (string, error) {
		asked = append(asked, named)
		return "/opt/chrome/chrome", nil
	})
	if !slices.Equal(asked, []string{""}) {
		t.Errorf("Require asked for %q, want one look for the Chrome that CHROME_BIN and PATH give", asked)
	}
}

// writeFile makes a file of the test, and its directory.
func writeFile(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

// skippedForChrome lists the calls of Skip and Skipf in the test files below dir that give a string that names Chrome (or Chromium),
// as file:line: a test that skips for a Chrome that is not there on its own.
func skippedForChrome(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (selector.Sel.Name != "Skip" && selector.Sel.Name != "Skipf") {
				return true
			}
			for _, argument := range call.Args {
				literal, ok := argument.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				if reason, err := strconv.Unquote(literal.Value); err == nil && strings.Contains(strings.ToLower(reason), "chrom") {
					found = append(found, fmt.Sprintf("%s:%d", path, fset.Position(call.Pos()).Line))
					break
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// The tests of the tools do not skip for a Chrome that is not there on their own, as a skip that CI cannot tell from a run of the tests
// is the one that this package ends: they ask Require, which fails where the run says that it has a Chrome.
func TestNoTestSkipsOnItsOwnForAChromeThatIsNotThere(t *testing.T) {
	for _, own := range skippedForChrome(t, filepath.Join("..")) {
		t.Errorf("%s skips for a Chrome that is not there: use chrometest.Require, which fails where %s is 1", own, RequireVariable)
	}
}

// The check above sees a skip that names Chrome, in whatever case and whether the name is in the reason or in what it is formatted
// with, and none that does not; and it looks at test files only. A check that finds nothing in the tests of today says nothing.
func TestTheCheckForASkipOfItsOwnSeesWhatItShouldAndNothingElse(t *testing.T) {
	dir := t.TempDir()
	source := `package x

import "testing"

func TestA(t *testing.T) { t.Skip("no Chrome to drive: set CHROME_BIN") }
func TestB(t *testing.T) { t.Skipf("no %s to drive", "chrome") }
func TestC(b *testing.B) { b.Skip("there is no google-chrome here") }
func TestD(t *testing.T) { t.Skip("the temporary directory is TMP on Windows") }
func TestE(t *testing.T) { t.Skipf("no %s", "bash") }
`
	if err := writeFile(filepath.Join(dir, "x_test.go"), source); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(dir, "y.go"), strings.Replace(source, "package x", "package y", 1)); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, position := range skippedForChrome(t, dir) {
		lines = append(lines, strings.TrimPrefix(position, dir+string(filepath.Separator)))
	}
	if want := []string{"x_test.go:5", "x_test.go:6", "x_test.go:7"}; !slices.Equal(lines, want) {
		t.Errorf("the check found %v, want %v", lines, want)
	}
}
