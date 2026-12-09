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

package ui

// pageOutFiles does nothing outside Linux.
func pageOutFiles() int { return 0 }

// unmapFiles does nothing outside Linux.
func unmapFiles() int { return 0 }

// trimCHeap does nothing outside Linux: what it gives back is what glibc's malloc keeps of the frames
// of GTK there.
func trimCHeap() bool { return false }
