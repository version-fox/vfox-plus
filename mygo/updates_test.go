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

//go:build !e2e

package main

import "testing"

// The variable that the end-to-end build reads to find the newest release does nothing here: the application asks GitHub, as
// pair.HostOptions.CheckRelease says of a nil function, whatever the environment names.
func TestTheNewestReleaseIsAskedOfGitHubWhateverTheEnvironmentNames(t *testing.T) {
	if checkRelease(map[string]string{"VFOX_PLUS_E2E_UPDATE_API": "http://127.0.0.1:9/releases/latest"}) != nil {
		t.Error("the application asks the address that VFOX_PLUS_E2E_UPDATE_API names, outside the end-to-end build")
	}
}
