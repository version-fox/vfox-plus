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

package pages

import "github.com/version-fox/vfox-plus/mygo/ui/kit"

// What the tests of the rows of the tools read of the row that ToolList makes.

// PlainToolRow is the row of tool as ToolList makes it, with the plain title of the list in place of the one that rolls its version: the row as it was before the
// title rolled, which a row with the title that rolls is not to be higher than.
func PlainToolRow(k kit.Ctx, text Text, rows ProjectRows, folder string, tool Tool, wrap bool, options ...ToolOption) kit.ListItemSpec {
	var o toolOptions
	for _, option := range options {
		option(&o)
	}
	item := toolRow(k, text, rows, folder, tool, func() Tool { return tool }, func() bool { return wrap }, o)
	item.TitleWidget = nil
	return item
}

// RollEms is the widest, in ems, that the version of a tool may be and still roll (rollEms), for a test to say in its message what the font decided.
const RollEms = rollEms

// Rolls says whether the version of a tool of the plugin sdk is a text of its own that rolls in the title of its row (rolls), in the window of env: at the text scale that
// the window has and in the font that it sets the interface in, as the row asks it. Whether a version that stands near the line (rollEms) rolls is for the font to say, and
// the fonts of the systems that the interface may be drawn in are not alike (`22.11.0-rc.1` is 5.3 ems wide in Ubuntu Sans and 6.1 in DejaVu Sans, which the system chooses
// where Ubuntu Sans is not installed), so a test that has to know asks and does not hold a list that is true of one font.
func Rolls(env *kit.Env, sdk, version string) bool {
	return rolls(kit.Ctx{Env: env}, kit.Type(kit.BodyLarge), sdk, version)
}
