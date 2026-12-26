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

	"github.com/version-fox/vfox-plus/mygo/core/update"
)

// checkRelease asks the address that VFOX_PLUS_E2E_UPDATE_API names for the newest release, which answers as the API of
// GitHub does (update.Check reads it as it reads that one), where the other builds ask GitHub: the web interface that this
// server serves shows what a newer release says, and what it shows where none can be read, without the network of the
// computer that runs the scenario. The desktop window of the end-to-end build asks the same address (mygo/ui/update_e2e.go).
// Without the variable the build asks GitHub, as the others do.
func checkRelease(environment map[string]string) func(context.Context) (update.Release, error) {
	api := environment["VFOX_PLUS_E2E_UPDATE_API"]
	if api == "" {
		return nil
	}
	return func(ctx context.Context) (update.Release, error) { return update.Check(ctx, nil, api) }
}

// checkReleaseEveryTime says that the server for other devices keeps nothing of what the address that VFOX_PLUS_E2E_UPDATE_API names
// answered: the scenarios serve a release of their own and change it between two questions (GitHub that cannot be reached, then a newer
// release with notes), and the page of each is to be answered with what is served then, and not with what an earlier page was told.
// It is so exactly where checkRelease asks that address: GitHub, which the build asks without the variable, is asked no oftener than
// by the other builds (see pair.HostOptions.CheckReleaseEveryTime). The desktop window has no such memory to turn off: it keeps no
// answer, and each press of its button asks again (mygo/ui/update.go).
func checkReleaseEveryTime(environment map[string]string) bool {
	return checkRelease(environment) != nil
}
