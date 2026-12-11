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

//go:build !linux

package gnomesession

import "errors"

// Run implements `gnome-session`, which needs Linux: GNOME Shell does not run anywhere else. Its arguments are read
// all the same, so that a request for help is answered on every system.
func Run(args []string) error {
	if _, err := parseArgs(args); err != nil {
		return err
	}
	return errors.New("gnome-session runs on Linux")
}
