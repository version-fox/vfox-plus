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

// Package pages holds what the pages of the desktop application (mygo/ui) and
// those of the phone app (mygo/phone/screens) decide and draw alike, so that a rule
// is written, and fixed, in one place: the dock of the tasks, which it draws
// (TaskDock), in the words of the web interface; the rows of the tools of a
// project, which it draws too (ToolList), with what each says and offers and which
// task it follows, and what the button that installs what a project misses
// installs (a version that is a path is never offered, nor sent); and where an
// action goes: to the place where the person started it, or nowhere (Action).
//
// The desktop reads its own state (mygo/state) and the phone the computer that it
// is paired with, through the remote protocol (mygo/phone/app); each turns what it
// reads into the values of this package, and implements the interfaces through
// which what this package draws reads the computer (Queue, ProjectRows) and the
// actions go (Backend). The package knows neither: both import it, and it imports neither; it
// draws with the components of mygo/ui/kit (see
// docs/en/dev/architecture.md#the-pages-of-the-desktop-and-the-phone).
//
// What it draws is made once and follows the state of the application, as the
// components of kit do: it takes a value, which it reads once, or a function giving
// one, which it follows, and what the methods of Queue and ProjectRows read of the
// stores and the signals of the application, it follows too. A row or a dock that
// changes changes in place, and keeps the focus and the pointer of the person who
// uses it.
package pages
