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

package scene_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
)

// The web interface chooses the picture of the overview as the desktop and the phone do (mygo/web/src/family.ts is
// family.go in another language), so the table that says which function has which picture is the same in the two. The test of
// the web interface (family.test.ts) reads the Go tables too, from the other side.
func TestTheTablesOfTheFamiliesAreThoseOfTheWebInterface(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "family.ts"))
	if err != nil {
		t.Fatal(err)
	}
	// The text of the braces or the brackets that follow the declaration of name.
	body := func(name, open, closing string) string {
		t.Helper()
		found := regexp.MustCompile(`(?s)export const ` + name + `\b[^=]*= \` + open + `(.*?)` + `\` + closing + `;`).FindSubmatch(source)
		if found == nil {
			t.Fatalf("family.ts has no table %s", name)
		}
		return string(found[1])
	}

	listed := map[string]scene.Family{}
	for _, entry := range regexp.MustCompile(`(?m)^\s*(\w+): "(\w*)",`).FindAllStringSubmatch(body("OPERATION_FAMILIES", "{", "}"), -1) {
		listed[entry[1]] = scene.Family(entry[2])
	}
	if !maps.Equal(listed, scene.OperationFamilies) {
		t.Errorf("the operations have the families\n  %v in family.ts\n  %v in family.go", listed, scene.OperationFamilies)
	}

	var families []scene.Family
	for _, entry := range regexp.MustCompile(`"(\w+)"`).FindAllStringSubmatch(body("FAMILIES", "[", "]"), -1) {
		families = append(families, scene.Family(entry[1]))
	}
	if !slices.Equal(families, scene.Families[:]) {
		t.Errorf("the families that have a picture are %v in family.ts and %v in family.go", families, scene.Families)
	}
}
