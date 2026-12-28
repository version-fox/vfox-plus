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

package picture_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The web interface has the picture of each function that the desktop and the phone have (mygo/web/src/family.ts is
// families.go in another language), so what the table says is the same in the two. The test of the web interface (family.test.ts)
// reads this table too, from the other side.
func TestThePicturesOfTheFamiliesAreThoseOfTheWebInterface(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "family.ts"))
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?s)export const FAMILY_MODES\b[^=]*= \{(.*?)\};`).FindSubmatch(source)
	if found == nil {
		t.Fatal("family.ts has no table FAMILY_MODES")
	}
	listed := map[scene.Family]picture.Mode{}
	for _, entry := range regexp.MustCompile(`(?m)^\s*(\w+): "(\w+)",`).FindAllStringSubmatch(string(found[1]), -1) {
		listed[scene.Family(entry[1])] = picture.Mode(entry[2])
	}
	if len(listed) != len(picture.FamilyModes) {
		t.Errorf("the pictures of the functions are\n  %v in family.ts\n  %v in families.go", listed, picture.FamilyModes)
	}
	for family, mode := range picture.FamilyModes {
		if listed[family] != mode {
			t.Errorf("the family %q has the picture %q in family.ts and %q in families.go", family, listed[family], mode)
		}
	}
}
