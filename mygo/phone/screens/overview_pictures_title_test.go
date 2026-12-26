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
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// The picture of the overview names the task of a parcel as the list of the tasks does, with one difference: the list says "Use
// globally" of every use that nothing says acts elsewhere (actsForTheUser: a task that says no scope is the user's), and a picture that
// said it of one of a computer that does not say where its uses act would say what is not so. The picture says "globally" only where the
// computer says that the use is the user's (scene.Parcel.Scope), and names every other use as the desktop does.
func TestTheTitleOfAUseInThePicturesSaysGloballyOnlyForTheScopeOfTheUser(t *testing.T) {
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	use := func(scope string) scene.Parcel {
		return scene.Parcel{Task: 4, Operation: "use", Sdk: "go", Version: "1.24", Scope: scope, Status: scene.StatusRunning}
	}
	for _, run := range []struct {
		name    string
		parcel  scene.Parcel
		english string
		chinese string
	}{
		{"global", use(scene.ScopeGlobal), "Use globally go@1.24", "设为全局 go@1.24"},
		{"project", use(scene.ScopeProject), "Use go@1.24", "使用 go@1.24"},
		// A computer of before the scopes says none, and so does one that says a scope that this version does not know.
		{"none", use(""), "Use go@1.24", "使用 go@1.24"},
		{"unknown", use("elsewhere"), "Use go@1.24", "使用 go@1.24"},
	} {
		t.Run(run.name, func(t *testing.T) {
			for lang, want := range map[i18n.Language]string{i18n.English: run.english, i18n.Chinese: run.chinese} {
				i18n.SetLanguage(lang)
				if got := parcelTitle(run.parcel); got != want {
					t.Errorf("%s: the title of %+v is %q, want %q", lang, run.parcel, got, want)
				}
			}
		})
	}
}

// What the scope of a parcel has nothing to say of keeps its words: an unuse is "Unuse go@1.24" whichever scope it acts in (the words
// do not say one), and the other tasks are named as before.
func TestTheScopeOfAParcelChangesTheTitleOfAUseAndNoOther(t *testing.T) {
	tasksInEnglish(t)
	for _, scope := range []string{scene.ScopeGlobal, scene.ScopeProject, ""} {
		for _, run := range []struct {
			operation string
			want      string
		}{
			{"unuse", "Unuse go@1.24"},
			{"", "Install go@1.24"},
			{"install", "Install go@1.24"},
			{"uninstall", "Uninstall go@1.24"},
		} {
			parcel := scene.Parcel{Operation: run.operation, Sdk: "go", Version: "1.24", Scope: scope}
			if got := parcelTitle(parcel); got != run.want {
				t.Errorf("the title of %q in the scope %q is %q, want %q", run.operation, scope, got, run.want)
			}
		}
		migrate := scene.Parcel{Operation: "migrate", Target: "/data/sdks", Scope: scope}
		if got, want := parcelTitle(migrate), "Move installed versions to /data/sdks"; got != want {
			t.Errorf("the title of a migration in the scope %q is %q, want %q", scope, got, want)
		}
	}
}
