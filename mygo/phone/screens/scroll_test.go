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

package screens

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// A list of the configuration of vfox that the computer changes while the settings show
// their top, far above it, shows as it is once the person scrolls down to it: as it shows
// once the window is laid out again, and what follows it where it belongs. mygo
// v1.0.0-beta.6 left the section in its old size, and the one after it 20 dp too high,
// where the scroll container was not kit's (kit.ScrollView).
func TestAListOfTheConfigChangedFarDownShowsAsItIs(t *testing.T) {
	f := settingsServer(t)
	f.config = append(f.config, remote.ConfigEntry{Key: "path.preserve", Value: "[/opt/corp/bin]", List: true})
	root := tsRoot(t, f)
	root.App().SelectTab(app.TabSettings)
	tt := newTester(t, root, 412, 700)
	settingsWaitLoaded(t, root)
	settingsWaitSections(t, tt)

	// More folders that vfox keeps on the PATH, set on the computer.
	const folders = "[/opt/corp/bin, /usr/local/go/bin, /home/me/.cargo/bin, /home/me/.local/bin]"
	f.mu.Lock()
	f.config[2].Value = folders
	f.mu.Unlock()
	root.Service().Refresh()
	// Nothing reads where the rows are before they show: a read would lay them out.
	tsWaitText(t, tt, folders+"\n"+i18n.TextIn(i18n.English, "configListReadOnly"))
	tsSettle(tt)

	for range 8 {
		tt.Scroll(ui.Point{X: 206, Y: 350}, 0, 300)
		tsSettle(tt)
	}
	shown := configRows(root, tt)
	// The window laid out again, as a change of the language of the toolkit has it.
	tt.SetLocale("en")
	tsSettle(tt)
	again := configRows(root, tt)
	if len(shown) == 0 || len(shown) != len(again) {
		t.Fatalf("the window shows %q of the configuration, and %q once it is laid out again", shown, again)
	}
	for i := range shown {
		if shown[i] != again[i] {
			t.Errorf("the configuration shows %s, and %s once the window is laid out again", shown[i], again[i])
		}
	}
}

// configRows says where the rows of the configuration of vfox, and what they hold, are,
// and the title of the section after them.
func configRows(root *Root, tt *ui.Tester) []string {
	var out []string
	for _, n := range nodes(root, tt) {
		if n.Rect.H <= 0 {
			continue
		}
		switch {
		case n.Scope == "proxy.url" || n.Scope == "legacyVersionFile.enable" || n.Scope == "path.preserve",
			n.Text == i18n.TextIn(i18n.English, "settingsAbout"):
			out = append(out, fmt.Sprintf("%s %q at %v", n.Role, n.Name+n.Text, n.Rect))
		}
	}
	return out
}

// The screens make their scroll containers with kit.ScrollView, which works around a
// layout of mygo, and name mygo's ui.ScrollView nowhere.
func TestTheScreensMakeTheirScrollContainersWithKit(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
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
			selector, ok := node.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "ScrollView" {
				return true
			}
			if pkg, ok := selector.X.(*ast.Ident); ok && mygoUI[pkg.Name] {
				t.Errorf("%s makes mygo's scroll container: use kit.ScrollView, which works around a layout of mygo (see its documentation)",
					fset.Position(selector.Pos()))
			}
			return true
		})
	}
	if read == 0 {
		t.Fatal("no Go file of the package was read")
	}
}
