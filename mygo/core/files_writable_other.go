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

//go:build !unix

package core

import "os"

// directoryWritable says yes for every directory: the read-only attribute of a folder is not one that stops a file from
// being written in it, and Explorer sets it on a folder that has a custom view, which is a folder of a project as much as
// any other.
func directoryWritable(string, os.FileInfo) bool { return true }

// fileWritable reports whether the file is not marked read-only, which is the one thing that stops it from being
// written (Go reads the attribute as the owner write bit of the mode).
func fileWritable(_ string, info os.FileInfo) bool {
	return info.Mode().Perm()&0o200 != 0
}
