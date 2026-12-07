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

// Package envvar reads the settings that the commands of vfxtool take from the
// environment, as the scripts of the shell that they replace read them.
package envvar

import (
	"os"
	"strconv"
)

// Int is the integer that the variable name holds, or def where it is unset or
// empty, as the shell's ${NAME:-def} reads it. A value that is no integer is an
// error, which names neither the variable nor its value: the caller says which.
func Int(name string, def int64) (int64, error) {
	text := os.Getenv(name)
	if text == "" {
		return def, nil
	}
	return strconv.ParseInt(text, 10, 64)
}
