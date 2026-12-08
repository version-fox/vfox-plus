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

package ui

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// configListing is what `vfox config --list` prints, with path.preserve set to preserve.
func configListing(preserve string) core.ProcessOutput {
	out := testsupport.FixtureOutput("config-list", 0)
	out.Stdout = strings.Replace(out.Stdout, "path.preserve = []", "path.preserve = "+preserve, 1)
	return out
}

// A list of the configuration of vfox that changes in the file of vfox while the settings show their top, far above it, shows
// as it is once the person scrolls down to it: as it shows once the window is laid out again, and what follows it where it
// belongs. mygo v1.0.0-beta.6 left the row in its old size, and the title of the section after it over its last lines, where
// the scroll container was not kit's (kit.ScrollView).
func TestAListOfTheConfigChangedOutOfViewShowsAsItIs(t *testing.T) {
	runner := testsupport.FixtureRunner().On("config --list", configListing("[/opt/corp/bin]"))
	ta := newTestApp(t, runner, windowWidth, 700, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.button("Settings")
	ta.until("the vfox configuration", func() bool { return ta.app.model().VfoxConfig.HasValue() })
	ta.settle()

	// More folders that vfox keeps in front on the PATH, set in its file. Nothing reads where the rows are before they show:
	// a read would lay them out.
	const folders = "[/opt/corp/bin /usr/local/go/bin /home/me/.cargo/bin /home/me/.local/bin /home/me/go/bin /opt/tools/bin]"
	runner.On("config --list", configListing(folders))
	<-ta.app.model().VfoxConfig.Load()
	for range 5 {
		ta.settle()
	}
	if value, _ := ta.app.model().VfoxConfig.Value(); !strings.Contains(fmt.Sprint(value), "/opt/tools/bin") {
		t.Fatalf("the configuration is %v", value)
	}

	for range 12 {
		ta.tester.Scroll(mui.Point{X: windowWidth / 2, Y: 350}, 0, 300)
		ta.settle()
	}
	shown := preservedRows(ta)
	// The window laid out again, as a change of the language of the toolkit has it.
	ta.tester.SetLocale("en")
	ta.settle()
	again := preservedRows(ta)
	if len(shown) == 0 || len(shown) != len(again) {
		t.Fatalf("the window shows %q of the configuration, and %q once it is laid out again", shown, again)
	}
	for i := range shown {
		if shown[i] != again[i] {
			t.Errorf("the settings show %s, and %s once the window is laid out again", shown[i], again[i])
		}
	}
}

// preservedRows says where the row of the directories that vfox keeps in front on the PATH, what it holds, and the title of
// the section after it are.
func preservedRows(ta *testApp) []string {
	var out []string
	for _, n := range ta.nodes() {
		if n.Rect.H <= 0 {
			continue
		}
		if n.Scope == "Directories kept in front" || n.Name == "Directories kept in front" || n.Text == "About" {
			out = append(out, fmt.Sprintf("%s %q at %v", n.Role, n.Name+n.Text, n.Rect))
		}
	}
	return out
}

// The pages make their scroll containers with kit.ScrollView, which works around a layout of mygo, and name mygo's
// ui.ScrollView nowhere, as the kit and the screens of the phone do.
func TestThePagesMakeTheirScrollContainersWithKit(t *testing.T) {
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
