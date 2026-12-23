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

//go:build e2e

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The end-to-end build asks the address that VFOX_PLUS_E2E_UPDATE_API names for the newest release, and GitHub without it.
func TestTheNewestReleaseIsAskedOfTheAddressThatTheEnvironmentNames(t *testing.T) {
	if checkRelease(map[string]string{}) != nil {
		t.Error("without VFOX_PLUS_E2E_UPDATE_API the build asks an address of its own, and not GitHub")
	}
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","name":"vfox+ 9.9.9","html_url":"https://github.com/version-fox/vfox-plus/releases/tag/v9.9.9","body":"## Notes"}`))
	}))
	t.Cleanup(server.Close)
	check := checkRelease(map[string]string{"VFOX_PLUS_E2E_UPDATE_API": server.URL})
	if check == nil {
		t.Fatal("with VFOX_PLUS_E2E_UPDATE_API the build asks GitHub")
	}
	release, err := check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if release.Version() != "9.9.9" || release.Body != "## Notes" || asked != 1 {
		t.Errorf("the release is %+v after %d questions, want 9.9.9 with its notes after one", release, asked)
	}
}
