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

package vfox_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// Operations lists every operation, which the places that have to know all of them hold themselves to (the families of the
// pictures of the overview, core/scene): a constant of the type that the list lacks would be an operation that they never
// meet in their tests.
func TestOperationsListsEveryOperationThatTheSourceDeclares(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "command.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var declared []string
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		if ident, typed := spec.Type.(*ast.Ident); typed && ident.Name == "VfoxOperation" {
			for i, name := range spec.Names {
				if literal, ok := spec.Values[i].(*ast.BasicLit); ok {
					declared = append(declared, literal.Value[1:len(literal.Value)-1])
				} else {
					t.Errorf("%s is not given as a text", name.Name)
				}
			}
		}
		return true
	})
	var listed []string
	for _, operation := range vfox.Operations {
		listed = append(listed, string(operation))
	}
	if len(declared) == 0 || !slices.Equal(declared, listed) {
		t.Errorf("the operations declared are %v, and Operations lists %v", declared, listed)
	}
	if len(slices.Compact(slices.Sorted(slices.Values(listed)))) != len(listed) {
		t.Errorf("an operation is listed twice: %v", listed)
	}
}
