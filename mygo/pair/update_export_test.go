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

package pair

// WaitingForTheRelease is how many requests wait for the look at GitHub that is under way at this moment: the one that began it
// and those that came while it was. A test of the requests that wait for a look waits for it to say how many it sent, and not for
// a pause that a slow machine makes too short.
func WaitingForTheRelease(s *Server) int { return int(s.updates.waiting.Load()) }
