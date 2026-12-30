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

import "github.com/egoist/mygo/ui"

// readOf is what assistive technology reads of the window of a tester, to compare with what it reads of another window: the
// nodes are numbered by their place in it, so that the tree is compared and not the IDs of the elements of each window.
func readOf(tt *ui.Tester) []ui.AccessInfo {
	nodes := tt.AccessAll()
	places := map[uint64]uint64{}
	for i := range nodes {
		places[nodes[i].ID] = uint64(i + 1)
	}
	for i := range nodes {
		nodes[i].ID, nodes[i].ParentID = places[nodes[i].ID], places[nodes[i].ParentID]
	}
	return nodes
}
