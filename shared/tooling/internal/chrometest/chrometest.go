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

// Package chrometest ends a test that drives Chrome where there is none to drive. The tests of the tools that drive it (the pictures of
// the web interface and of the gateway, the heap of the web interface, the checks of the awake and of the motion of a page) skip on a
// computer that has no Chrome, as a person's often has not. On a runner of CI that has lost its Chrome the same skip is a green run of
// the tests that are the only proof that those checks fail on a page that is broken, so the run says that it has one (RequireVariable),
// and then the test fails. Only tests import it.
package chrometest

import (
	"os"
	"testing"
)

// RequireVariable is the environment variable that makes a Chrome that is not there the failure of the test, where it is "1", and not its
// skip. The step of CI that runs the tests of the tools sets it: its runners have a Chrome, and a test that did not drive one has not run.
const RequireVariable = "VFOX_PLUS_REQUIRE_CHROME"

// Require is the Chrome that the test drives, as find looks for it (chrome.Find, which the tests of every package that drives Chrome pass:
// the package chrome cannot be imported here, as its own tests import this one). Where there is none the test ends: it fails if
// RequireVariable is "1", and is skipped otherwise.
func Require(t testing.TB, find func(named string) (string, error)) string {
	t.Helper()
	binary, err := find("")
	if err == nil {
		return binary
	}
	if os.Getenv(RequireVariable) == "1" {
		t.Fatalf("%s is 1, so the tests that drive Chrome may not be skipped, and there is no Chrome to drive: %v", RequireVariable, err)
	}
	t.Skipf("no Chrome to drive: set CHROME_BIN (%s=1 fails the test instead)", RequireVariable)
	return ""
}
