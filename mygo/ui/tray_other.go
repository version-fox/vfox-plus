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

import (
	"github.com/egoist/mygo"
)

// listenClicks has a click on the icon call activate.
func listenClicks(icon *mygo.Tray, activate func()) { icon.OnClick(activate) }

// place is where the icon is on the screen, once the desktop has it there (see placedTray).
func (t *nativeTray) place() (x, y, width, height int, ok bool) {
	bounds := t.icon.Bounds()
	return bounds.X, bounds.Y, bounds.Width, bounds.Height, bounds.Width > 0 && bounds.Height > 0
}
