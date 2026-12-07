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

package pages_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
)

// TestThePagesAskForMessagesThatTheCataloguesHave reads the code of the package, and
// checks that every message that it says, through its Text, which it calls text, with a
// key that is a literal, is in the shared catalogues: a key that they lack would show
// as its name, on the desktop and on the phone. The tests of the pages say the messages
// that they draw too, and fail on a key that no catalogue has (textIn).
func TestThePagesAskForMessagesThatTheCataloguesHave(t *testing.T) {
	english := catalogue(t, i18n.English)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if name, ok := call.Fun.(*ast.Ident); !ok || name.Name != "text" {
				return true
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			checked++
			if _, ok := english[key]; !ok {
				t.Errorf("%s: the key %q is not in the catalogues", path, key)
			}
			if len(call.Args)%2 != 1 {
				t.Errorf("%s: %q is given its arguments in pairs that do not match", path, key)
			}
			return true
		})
	}
	if checked < 10 {
		t.Fatalf("only %d messages were found in the code: the scan is looking in the wrong place", checked)
	}
}
