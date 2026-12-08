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

//go:build linux

package ui

import (
	"os"
	"testing"
)

// The application draws on the CPU unless the user says otherwise (MYGO_GPU), which keeps Mesa and its compiler out of the
// process, and sets nothing that GTK 4 does not read: GDK_GL was GTK 3's, and mygo turns GDK's OpenGL and Vulkan off itself.
func TestTheApplicationDrawsOnTheCPUUnlessTheUserSaysOtherwise(t *testing.T) {
	for _, name := range []string{"MYGO_GPU", "GDK_GL"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	prepareProcess()
	if got := os.Getenv("MYGO_GPU"); got != "0" {
		t.Errorf("MYGO_GPU is %q, want 0", got)
	}
	if got, set := os.LookupEnv("GDK_GL"); set {
		t.Errorf("GDK_GL is set to %q, which GTK 4 does not read", got)
	}
	t.Setenv("MYGO_GPU", "1")
	prepareProcess()
	if got := os.Getenv("MYGO_GPU"); got != "1" {
		t.Errorf("the choice of the user became %q", got)
	}
}
