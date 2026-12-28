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

import (
	"context"

	"github.com/version-fox/vfox-plus/mygo/core/update"
)

// checkRelease is nil: the server for other devices asks GitHub for the newest release of the application (see
// pair.HostOptions.CheckRelease).
func checkRelease(map[string]string) func(context.Context) (update.Release, error) { return nil }

// checkReleaseEveryTime is false: the server for other devices keeps what GitHub answered, as GitHub answers a computer that sends no
// token sixty times in an hour (see pair.HostOptions.CheckReleaseEveryTime).
func checkReleaseEveryTime(map[string]string) bool { return false }
