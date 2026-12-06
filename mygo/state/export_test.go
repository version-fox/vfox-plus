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

package state

import "testing"

// RunAsRoot has the application run as root, or as another user, for the test: whatever
// the one that runs it is.
func RunAsRoot(t *testing.T, root bool) {
	t.Helper()
	before := runsAsRoot
	runsAsRoot = func() bool { return root }
	t.Cleanup(func() { runsAsRoot = before })
}
