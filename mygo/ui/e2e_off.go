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

package ui

// The builds without the tag e2e, which are the releases, have no hook for the
// end-to-end tests.

func (a *App) startE2E() {}

// mainWindowState is the name under which the size and the place of the window are kept.
const mainWindowState = "main"

// windowStateKey names what is remembered of the window.
func (a *App) windowStateKey() string { return mainWindowState }

func (a *App) reportTray(trayIcon) {}

func (a *App) windowSize() (width, height int) { return defaultWidth, defaultHeight }

// allowsSeveralInstances tells whether more than one application may run: never,
// outside the end-to-end tests.
func (a *App) allowsSeveralInstances() bool { return false }
