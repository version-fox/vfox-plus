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
	"testing"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// rowTexts is what the row of the project called name says on screen: the texts whose scope is the title of that row.
func (ta *testApp) rowTexts(name string) []string {
	ta.t.Helper()
	var texts []string
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleText && n.Text != "" && n.Scope == name {
			texts = append(texts, n.Text)
		}
	}
	return texts
}

// A project in a group has the name of the group as a tag beside its name in its row, as the web interface has it; a project in no
// group has no tag, so that its row says nothing of one.
func TestTheRowOfAProjectShowsTheNameOfItsGroup(t *testing.T) {
	ta, _, _ := groupApp(t, []string{"alpha", "beta"}, []string{"web", "alpha"})
	ta.button("Projects")
	ta.settle()
	ta.until("the row of alpha", func() bool { return len(ta.rowTexts("alpha")) > 0 })
	if !contains(ta.rowTexts("alpha"), "web") {
		t.Errorf("the row of alpha in the group web says %q, not the group", ta.rowTexts("alpha"))
	}
	if contains(ta.rowTexts("beta"), "web") {
		t.Errorf("the row of beta, which is in no group, says the group web: %q", ta.rowTexts("beta"))
	}
}

// The tag of the group comes into the row when the project joins the group, and goes out of it when the project leaves, while the
// row of the project stays where it is.
func TestTheGroupTagOfARowComesAndGoesAsTheProjectJoinsAndLeaves(t *testing.T) {
	ta, model, folders := groupApp(t, []string{"alpha"}, []string{"web"})
	ta.button("Projects")
	ta.settle()
	if contains(ta.rowTexts("alpha"), "web") {
		t.Fatalf("alpha is in no group yet, and its row says %q", ta.rowTexts("alpha"))
	}
	if _, err := model.AddToGroup("web", folders["alpha"]); err != nil {
		t.Fatal(err)
	}
	ta.until("the tag of the group", func() bool { return contains(ta.rowTexts("alpha"), "web") })
	if _, err := model.RemoveFromGroup(folders["alpha"]); err != nil {
		t.Fatal(err)
	}
	ta.until("the tag gone", func() bool { return !contains(ta.rowTexts("alpha"), "web") })
}
