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

//go:build !windows

package atomicfile

import "os"

// replace renames the file at name over target. A rename of Unix replaces a file
// whatever holds it open, and whatever its mode: what has the file open keeps
// reading the old one.
func replace(name, target string) error { return os.Rename(name, target) }

// held reports whether err says that another program holds a file, which Unix
// never does.
func held(error) bool { return false }
