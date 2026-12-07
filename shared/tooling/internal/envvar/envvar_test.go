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

package envvar

import "testing"

func TestIntReadsTheVariableOrTheDefault(t *testing.T) {
	const name = "VFXTOOL_ENVVAR_TEST"
	for value, want := range map[string]int64{"": 900, "0": 0, "8": 8, "262144": 262144, "-1": -1} {
		t.Setenv(name, value)
		if got, err := Int(name, 900); err != nil || got != want {
			t.Errorf("%q: got %d %v, want %d", value, got, err, want)
		}
	}
	for _, value := range []string{"fast", "1.5", " 8", "8s", "99999999999999999999"} {
		t.Setenv(name, value)
		if got, err := Int(name, 900); err == nil {
			t.Errorf("%q: got %d, want an error", value, got)
		}
	}
}

func TestIntOfAnUnsetVariableIsTheDefault(t *testing.T) {
	if got, err := Int("VFXTOOL_ENVVAR_TEST_THAT_IS_NEVER_SET", 10); err != nil || got != 10 {
		t.Errorf("got %d %v", got, err)
	}
}
