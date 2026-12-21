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

package shells

import "testing"

// An alias that names the command defines it: it does not run it, so the shell is not activated by it.
func TestAnAliasDoesNotActivate(t *testing.T) {
	if activates("bash", "alias x='vfox activate bash'\n") {
		t.Error("an alias counted as an activation")
	}
	if !activates("bash", "eval \"$(vfox activate bash)\"\n") {
		t.Error("a plain activation was not found")
	}
}
