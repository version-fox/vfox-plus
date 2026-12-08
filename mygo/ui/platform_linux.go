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

//go:build linux

package ui

import (
	"log"
	"os"

	"github.com/ebitengine/purego"
)

// prepareProcess does what the application needs before mygo starts GTK.
//
// GTK names the window after the program: the application id on Wayland and the
// window class on X11, which the desktop entry (dev.vfox.VfoxPlus.desktop)
// refers to. GTK takes the name from g_get_prgname, which a Go program does not
// set, so it is set here, through the GLib that GTK loads anyway.
//
// mygo draws on the GPU where there is one, through Vulkan, and GTK with OpenGL or
// Vulkan, which load a driver of Mesa, and with the software drivers of a machine
// without a GPU their compiler LLVM: more than the application takes. The pages of
// vfox+ are drawn on the CPU in a fraction of a millisecond, so the application
// keeps to the CPU, unless the user sets MYGO_GPU, which says otherwise (another
// value draws with Vulkan on a GPU, and MYGO_GPU=1 even on Mesa's lavapipe without
// one). With MYGO_GPU=0, mygo has GTK draw with Cairo and turns GDK's OpenGL and
// Vulkan off itself (GDK_DISABLE), unless the user chose GTK's renderer. GTK 4 does
// not read GDK_GL, which GTK 3 took for that.
func prepareProcess() {
	if _, set := os.LookupEnv("MYGO_GPU"); !set {
		if err := os.Setenv("MYGO_GPU", "0"); err != nil {
			log.Printf("cannot choose the renderer: %v", err)
		}
	}
	glib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		log.Printf("cannot name the window: %v", err)
		return
	}
	var setProgramName func(name string)
	purego.RegisterLibFunc(&setProgramName, glib, "g_set_prgname")
	setProgramName(ApplicationID)
}
