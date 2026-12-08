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

package picture

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// valueOf is what v gives, a T or a function giving one, as a function that the bindings and the paintings of a picture
// call: the value itself, or a memo of the function, which runs it once for each change of what it read. The pictures take
// their specs so, as the components of kit do.
func valueOf[T any](v any) func() T {
	switch v := v.(type) {
	case T:
		return func() T { return v }
	case func() T:
		return ui.NewMemoFunc(v, nil).Get
	}
	panic(fmt.Sprintf("picture: a value of %T", v))
}

// isFunc reports whether v, a T or a function giving one, is a function, which may give another T: a value never changes,
// and nothing need follow it.
func isFunc[T any](v any) bool {
	_, ok := v.(func() T)
	return ok
}
