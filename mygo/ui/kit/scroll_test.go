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

package kit

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// boxOutOfView is where a box that a scroll container holds out of view, the text in
// it and the text after it are once the box is scrolled into view, and how high what
// the container holds is.
type boxOutOfView struct {
	text, box, after ui.Rect
	extent           float32
}

func (b boxOutOfView) String() string {
	return fmt.Sprintf("text %v, box %v, after %v, extent %v", b.text, b.box, b.after, b.extent)
}

// layOutOutOfView makes, with scroll, a scroll container of 300 by 400 that holds, below
// 1000 DIP of room, a box that holds a box that holds a text, and a text after it, and
// scrolls the box into view. The text changes once, before the box has shown, where
// changed says so; else the container is made with the text that it changes to.
func layOutOutOfView(t *testing.T, scroll func() ui.Element, changed bool) boxOutOfView {
	t.Helper()
	const last = "Three words here\nand a second line"
	value := ui.NewSignal(last)
	if changed {
		value = ui.NewSignal("One")
	}
	var container, content, box, text, after ui.Element
	tt := ui.NewTester(func() {
		container = scroll().Style(s.Width(s.Fill), s.Height(s.Fill))
		container.Children(func() {
			content = ui.Column().Style(s.Align(s.Start), s.Padding(8))
			content.Children(func() {
				ui.Box().Style(s.Height(1000))
				ui.Column().Children(func() {
					box = ui.Row().Style(s.Padding(8))
					box.Children(func() { text = ui.Text(value.Get) })
				})
				after = ui.Text("after")
				ui.Box().Style(s.Height(500))
			})
		})
	}, 300, 400)
	t.Cleanup(tt.Close)
	tt.Frame()
	if changed {
		value.Set(last)
		tt.Frame()
	}
	// Nothing reads where the box is before it shows: a read would lay it out.
	container.ScrollTo(0, 900)
	tt.Frame()
	return boxOutOfView{text: text.Bounds(), box: box.Bounds(), after: after.Bounds(), extent: content.Bounds().H}
}

// A box that kit's scroll container holds out of view, whose text changes before it shows,
// is laid out as one made with that text once it shows.
func TestAScrollViewLaysOutABoxChangedOutOfViewAsItIs(t *testing.T) {
	want := layOutOutOfView(t, ScrollView, false)
	if got := layOutOutOfView(t, ScrollView, true); got != want {
		t.Errorf("the box changed out of view shows %v, where one made with its text shows %v", got, want)
	}
}

// The canary of the pose of ScrollView: mygo's own scroll container leaves a box that it
// holds out of view in an old size, as mygo v1.0.0-beta.6 does (egoist/mygo#3112). A mygo
// that lays the box out right fails it, and the pose and this test go.
func TestMygoStillLeavesABoxChangedOutOfViewStale(t *testing.T) {
	want := layOutOutOfView(t, ui.ScrollView, false)
	if got := layOutOutOfView(t, ui.ScrollView, true); got == want {
		t.Fatal("mygo lays out a box that its scroll container holds out of view as it is " +
			"(reported as egoist/mygo#3112, laid out right on mygo's main branch since egoist/mygo#3088): " +
			"make kit.ScrollView ui.ScrollView again, without its pose, and drop this test")
	}
}

// The other files of the package make their scroll containers with ScrollView, which works
// around the layout of mygo, and name mygo's ui.ScrollView nowhere else.
func TestTheKitMakesItsScrollContainersWithScrollView(t *testing.T) {
	for _, at := range mygoScrollViews(t, "ScrollView") {
		t.Errorf("%s makes mygo's scroll container: use kit.ScrollView, which works around a layout of mygo (see its documentation)", at)
	}
}

// mygoScrollViews returns where the Go files of the package, but its tests, name mygo's
// ui.ScrollView, outside the function of the package named own.
func mygoScrollViews(t *testing.T, own string) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var found []string
	read := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		read++
		// The names that the file gives mygo's package ui.
		mygoUI := map[string]bool{}
		for _, spec := range file.Imports {
			if path, _ := strconv.Unquote(spec.Path.Value); path == "github.com/egoist/mygo/ui" {
				name := "ui"
				if spec.Name != nil {
					name = spec.Name.Name
				}
				mygoUI[name] = true
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if fn, ok := node.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == own {
				return false
			}
			selector, ok := node.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "ScrollView" {
				return true
			}
			if pkg, ok := selector.X.(*ast.Ident); ok && mygoUI[pkg.Name] {
				found = append(found, fset.Position(selector.Pos()).String())
			}
			return true
		})
	}
	if read == 0 {
		t.Fatal("no Go file of the package was read")
	}
	return found
}
