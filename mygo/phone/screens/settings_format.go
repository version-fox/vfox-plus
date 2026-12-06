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
	"strconv"
	"strings"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// The bounds of the port of the connection of other devices, as the web's field
// takes them.
const (
	settingsMinPort = 1024
	settingsMaxPort = 65535
)

// settingsInvalidLines says which lines of the extra environment are not KEY=VALUE,
// by their numbers from one.
func settingsInvalidLines(lines []int) string {
	numbers := make([]string, len(lines))
	for i, line := range lines {
		numbers[i] = strconv.Itoa(line)
	}
	key := "setEnvInvalidLines"
	if len(lines) == 1 {
		key = "setEnvInvalidLine"
	}
	return message(key, "lines", strings.Join(numbers, i18n.Text("listSep")))
}

// settingsParsePort reads the port that the field holds. It is a whole number from
// settingsMinPort to settingsMaxPort, with the spaces at its ends ignored.
func settingsParsePort(text string) (int, bool) {
	port, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || port < settingsMinPort || port > settingsMaxPort {
		return 0, false
	}
	return port, true
}
