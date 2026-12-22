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

package installs

import "testing"

// The paths of Windows are the same whatever the case of their letters; the
// paths of the other systems are not.
func TestCutPrefixFoldsTheCaseOnWindows(t *testing.T) {
	if rest, ok := cutPrefix("c:/users/me/.vfox/sdk", "C:/Users/Me/", true); !ok || rest != ".vfox/sdk" {
		t.Errorf("windows: %q %v", rest, ok)
	}
	if _, ok := cutPrefix("c:/users/me/.vfox/sdk", "C:/Users/Me/", false); ok {
		t.Error("elsewhere the case counts")
	}
	if _, ok := cutPrefix("c:/u", "C:/Users/", true); ok {
		t.Error("a shorter path is outside")
	}
}
