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

package screens

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// TestMain runs the tests of the screens, and fails them when a screen asked for a message that the catalogues
// lack, which it shows as its key: a key that the code computes, from a table or a variable, escapes the test of
// the literal keys in package i18n, and not the screens that say it.
func TestMain(m *testing.M) {
	code := m.Run()
	if missing := i18n.Missing(); len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "FAIL: the screens asked for messages that the catalogues lack: %s\n", strings.Join(missing, ", "))
		code = 1
	}
	os.Exit(code)
}
