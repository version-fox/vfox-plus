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
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The projects that ask for a version of the plan are listed as the language lists things: with a comma in English, and with the
// enumeration comma in Chinese, which the line follows when the language changes while the preview is open.
func TestTheProjectsThatAskForAVersionOfThePlanAreListedAsTheLanguageListsThings(t *testing.T) {
	ta := defaultApp(t)
	var folders []string
	for _, name := range []string{"alpha", "beta"} {
		folder := namedProject(t, name, "[tools]\nnodejs = \"22\"\n")
		if _, err := ta.app.model().Projects.Add(folder); err != nil {
			t.Fatal(err)
		}
		folders = append(folders, folder)
	}
	ta.until("what vfox says of the projects", func() bool {
		for _, folder := range folders {
			if resource := ta.app.model().Projects.Status(folder); !resource.HasValue() || resource.IsLoading() {
				return false
			}
		}
		return true
	})
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	ta.settle()
	ta.button("Plan")
	field, ok := ta.find(kit.RoleTextField, "Plugins and versions")
	if !ok {
		t.Fatalf("no field for the plan: %q", ta.texts())
	}
	ta.fill(field, "nodejs@22", false)
	ta.button("Preview")
	ta.mustText("Commands")
	ta.settle()
	listed := func(want string) bool {
		for _, text := range ta.texts() {
			if strings.Contains(text, "nodejs@22") && strings.Contains(text, want) {
				return true
			}
		}
		return false
	}
	if !listed("(asked for by alpha, beta)") {
		t.Fatalf("the projects that ask for the version are not listed in English: %q", ta.texts())
	}
	ta.inLanguage(settings.LanguageSimplifiedChinese)
	ta.settle()
	if !listed("（alpha、beta 需要）") {
		t.Errorf("the projects that ask for the version are not listed in Chinese: %q", ta.texts())
	}
}
