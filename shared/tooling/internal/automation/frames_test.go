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

package automation

import "testing"

// overviewPictures is what the overview shows of its pictures in the build of the end-to-end scenarios: each says how many
// frames it drew.
func overviewPictures() Tree {
	return Tree{Window: 1, Nodes: []Node{
		{ID: "1", Role: "button", Key: "activity conveyor", Label: "Installing java@21", Description: "frames: 12"},
		{ID: "2", Role: "button", Key: "atlas", Label: "Map of this computer", Description: "frames: 0"},
		{ID: "3", Role: "button", Key: "all-tasks", Label: "All tasks", Description: "Show all tasks"},
		{ID: "4", Role: "button", Key: "atlases", Label: "Other", Description: "frames: 7"},
	}}
}

func TestANodeSaysHowManyFramesItDrew(t *testing.T) {
	for _, tc := range []struct {
		description string
		frames      int
		ok          bool
	}{
		{"frames: 12", 12, true},
		{"frames: 0", 0, true},
		{"frames: 1234567", 1234567, true},
		{"", 0, false},
		{"frames: ", 0, false},
		{"frames: many", 0, false},
		{"frames: -3", 0, false},
		{"Map of this computer", 0, false},
		{"12 frames", 0, false},
	} {
		frames, ok := Node{Description: tc.description}.Frames()
		if frames != tc.frames || ok != tc.ok {
			t.Errorf("Frames of %q = %d, %v, want %d, %v", tc.description, frames, ok, tc.frames, tc.ok)
		}
	}
}

func TestATreeSaysHowManyFramesAPictureDrewByItsKey(t *testing.T) {
	tree := overviewPictures()
	for key, want := range map[string]int{"activity conveyor": 12, "activity": 12, "atlas": 0, "atlases": 7} {
		if frames, ok := tree.Frames(key); !ok || frames != want {
			t.Errorf("Frames(%q) = %d, %v, want %d", key, frames, ok, want)
		}
	}
	// A key that is only the start of another, an element that counts no frames, and one that is not there.
	for _, key := range []string{"atl", "all-tasks", "overview", ""} {
		if frames, ok := tree.Frames(key); ok {
			t.Errorf("Frames(%q) = %d, true, want none", key, frames)
		}
	}
	if _, ok := (Tree{}).Frames("atlas"); ok {
		t.Error("an empty tree counts frames")
	}
}
