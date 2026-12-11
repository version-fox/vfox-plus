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

import (
	"net/http"
	"slices"
)

// Mux is the ServeMux of a server that other devices reach, that of the application or the gateway, which keeps the
// pattern of every route that it is given. Their tests take every route of the server from it: a request of another site
// that changes something is refused on each of them, on a route that is added later too (see crossorigin_test.go).
type Mux struct {
	*http.ServeMux
	patterns []string
}

// NewMux makes a Mux that has no route yet.
func NewMux() *Mux { return &Mux{ServeMux: http.NewServeMux()} }

// Handle registers handler for pattern, as http.ServeMux.Handle does, and keeps the pattern.
func (m *Mux) Handle(pattern string, handler http.Handler) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.Handle(pattern, handler)
}

// HandleFunc registers handler for pattern, as http.ServeMux.HandleFunc does, and keeps the pattern.
func (m *Mux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.HandleFunc(pattern, handler)
}

// Patterns are the patterns of the routes, in the order in which they were given.
func (m *Mux) Patterns() []string { return slices.Clone(m.patterns) }
