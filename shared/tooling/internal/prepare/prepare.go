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

// Package prepare implements `vfxtool prepare`, a port of
// mygo/tools/prepare.sh.
//
// It collects the inputs of the mygo application that are not committed in
// its module, into assets/, where the application embeds them:
//
//   - icons/: the SVGs of the symbols that shared/icons.json names, cut out of
//     the npm package that it pins (see icons.go);
//   - icons.json: the symbols of the icons, by meaning (shared/icons.json);
//   - i18n/*.arb: the catalogues of shared/i18n, as they are;
//   - profiles/*.json: the profiles of the plugins in shared/profile/plugins, as
//     they are;
//   - tray.png: the icon of the tray, the fox of the application icon on its own
//     (package appicon), which the repository holds no picture of;
//   - licenses.txt: the licenses of what the application and the phone app are built
//     from, for every build that ships (see licenseTargets).
//
// With --fetch it only makes sure that the package of the icons is in the
// cache, which is all that needs the network (apart from the licenses of the Go
// modules, which need `go mod download`): the sandbox does that in its `deps`
// task, and its other tasks run offline.
package prepare

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appicon"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/golicenses"
)

// config holds the parsed command line.
type config struct {
	assets string
	root   string
	fetch  bool
}

// usage is the command line.
const usage = "Usage: prepare [--fetch] [--assets DIR] [--root DIR]"

// licenseTargets are the builds that ship, which the licenses of the Go modules are
// checked and collected for, as vfxtool golicenses --target reads them: the desktop
// application for Linux and for Windows, in the two architectures that the release
// builds (.github/workflows/release.yml), and the phone app, a main package of its own,
// for the three ABIs that mygo builds for Android. What a build compiles in depends on
// the system that it is built for, and every one of them embeds licenses.txt, which
// lists the modules of all of them, so each build carries the notices of what it has.
// A test keeps the list in step with the builds of the release workflow.
var licenseTargets = []string{
	"linux/amd64",
	"linux/arm64",
	"windows/amd64",
	"windows/arm64",
	"./phone:android/arm64",
	"./phone:android/arm",
	"./phone:android/amd64",
}

// Run collects the embedded assets of the mygo application.
func Run(args []string) error {
	cfg, err := parseArgs(args)
	if err != nil {
		return err
	}
	root, err := ResolveRoot(cfg.root)
	if err != nil {
		return err
	}
	shared := filepath.Join(filepath.Dir(root), "shared")
	assets := resolveAssetsDir(cfg.assets, root)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	manifest, err := readManifest(filepath.Join(shared, "icons.json"))
	if err != nil {
		return err
	}
	tarball, err := fetchTarball(ctx, manifest.Source, os.Stdout)
	if err != nil {
		return err
	}
	if cfg.fetch {
		fmt.Printf("The icons are in %s\n", tarball)
		return nil
	}
	set, err := readIconSet(tarball)
	if err != nil {
		return err
	}

	// rm -rf assets/icons assets/i18n assets/profiles, then make them again.
	for _, name := range []string{"icons", "i18n", "profiles"} {
		dir := filepath.Join(assets, name)
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove %s: %w", dir, err)
		}
		if err := os.MkdirAll(dir, 0o777); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}

	if err := writeIcons(set, manifest.symbols(), filepath.Join(assets, "icons")); err != nil {
		return err
	}
	if err := copyFiles(shared, "icons.json", assets); err != nil {
		return err
	}
	if err := copyFiles(filepath.Join(shared, "i18n"), "*.arb", filepath.Join(assets, "i18n")); err != nil {
		return err
	}
	if err := copyFiles(filepath.Join(shared, "profile", "plugins"), "*.json", filepath.Join(assets, "profiles")); err != nil {
		return err
	}
	if err := writeTrayIcon(filepath.Join(assets, "tray.png")); err != nil {
		return err
	}
	// The Apache License 2.0 of the icons is the one of this repository.
	if err := writeLicenses(filepath.Join(root, "NOTICE.txt"), filepath.Join(filepath.Dir(root), "LICENSE"), manifest.Source, filepath.Join(assets, "licenses.txt")); err != nil {
		return err
	}

	// The licenses of the Go modules need them in the module cache.
	if os.Getenv("MYGO_SKIP_LICENSES") == "" {
		dl := exec.Command("go", "mod", "download")
		dl.Dir = root
		dl.Stdout = os.Stdout
		dl.Stderr = os.Stderr
		if err := dl.Run(); err != nil {
			return fmt.Errorf("go mod download in %s: %w", root, err)
		}
		args := []string{
			"--module", root,
			"--output", filepath.Join(assets, "licenses.txt"),
			"--append",
		}
		for _, target := range licenseTargets {
			args = append(args, "--target", target)
		}
		if err := golicenses.Run(args); err != nil {
			return fmt.Errorf("collect Go module licenses: %w", err)
		}
	}

	fmt.Printf("Prepared %s\n", assets)
	return nil
}

// parseArgs parses [--fetch] [--assets DIR] [--root DIR].
func parseArgs(args []string) (config, error) {
	var cfg config
	fs := flag.NewFlagSet("vfxtool prepare", flag.ContinueOnError)
	fs.BoolVar(&cfg.fetch, "fetch", false, "only make sure that the npm package of the icons is in the cache")
	fs.StringVar(&cfg.assets, "assets", "", "output assets directory (default: <mygo>/assets)")
	fs.StringVar(&cfg.root, "root", "", "mygo module directory (default: located from the current directory)")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), usage+"\n")
	}
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if rest := fs.Args(); len(rest) != 0 {
		return config{}, errors.New(usage)
	}
	return cfg, nil
}

// resolveAssetsDir returns the --assets flag when given, else <root>/assets.
func resolveAssetsDir(flagVal, root string) string {
	if flagVal != "" {
		return flagVal
	}
	return filepath.Join(root, "assets")
}

// copyFiles copies the files of srcDir that match pattern to dstDir, and fails
// when there are none.
func copyFiles(srcDir, pattern, dstDir string) error {
	matches, err := filepath.Glob(filepath.Join(srcDir, pattern))
	if err != nil {
		return fmt.Errorf("list %s: %w", filepath.Join(srcDir, pattern), err)
	}
	if len(matches) == 0 {
		return fmt.Errorf("no %s in %s", pattern, srcDir)
	}
	for _, src := range matches {
		data, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("read %s: %w", src, err)
		}
		dst := filepath.Join(dstDir, filepath.Base(src))
		if err := os.WriteFile(dst, data, 0o666); err != nil {
			return fmt.Errorf("write %s: %w", dst, err)
		}
	}
	return nil
}

// trayIconSize is the side of the icon of the tray in pixels: the 16 points that a tray
// icon takes, at twice the resolution, which is the size that mygo asks for.
const trayIconSize = 32

// writeTrayIcon draws the icon of the tray, a PNG: the fox of the application icon without
// its plate, whose orange shows on a light panel as on a dark one.
func writeTrayIcon(output string) error {
	var data bytes.Buffer
	if err := png.Encode(&data, appicon.RenderFox(trayIconSize)); err != nil {
		return fmt.Errorf("draw the tray icon: %w", err)
	}
	if err := os.WriteFile(output, data.Bytes(), 0o666); err != nil {
		return fmt.Errorf("write %s: %w", output, err)
	}
	return nil
}

// writeLicenses builds licenses.txt from NOTICE.txt and the license text of the
// icons, which says where the icons come from (before --append adds the Go
// modules).
func writeLicenses(noticePath, licensePath string, source iconSource, output string) error {
	notice, err := os.ReadFile(noticePath)
	if err != nil {
		return fmt.Errorf("read %s: %w", noticePath, err)
	}
	license, err := os.ReadFile(licensePath)
	if err != nil {
		return fmt.Errorf("read %s: %w", licensePath, err)
	}
	rule := strings.Repeat("=", 80)
	var out strings.Builder
	out.Write(notice)
	out.WriteString("\n\n" + rule + "\nMaterial Symbols Rounded (the icons)\n" + rule + "\n\n")
	out.WriteString("Material Symbols, by Google (https://github.com/google/material-design-icons),\n")
	out.WriteString("as packaged by Iconify in " + source.Package + " " + source.Version + " (https://github.com/iconify/icon-sets).\n")
	out.WriteString("Licensed under the Apache License, Version 2.0:\n\n")
	out.Write(license)
	if !strings.HasSuffix(string(license), "\n") {
		out.WriteString("\n")
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o777); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(output), err)
	}
	if err := os.WriteFile(output, []byte(out.String()), 0o666); err != nil {
		return fmt.Errorf("write %s: %w", output, err)
	}
	return nil
}

// ResolveRoot returns the mygo module directory: flagRoot when given, else the one
// that is found from the current directory or from the program.
func ResolveRoot(flagRoot string) (string, error) {
	if flagRoot != "" {
		abs, err := filepath.Abs(flagRoot)
		if err != nil {
			return "", fmt.Errorf("resolve --root %s: %w", flagRoot, err)
		}
		if !isMygoRoot(abs) {
			return "", fmt.Errorf("--root %s holds no mygo module (no go.mod)", abs)
		}
		return abs, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	if root, ok := locateMygoRoot(cwd); ok {
		return root, nil
	}
	if exe, err := os.Executable(); err == nil {
		if root, ok := locateMygoRoot(filepath.Dir(exe)); ok {
			return root, nil
		}
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		candidate := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "mygo")
		if abs, err := filepath.Abs(candidate); err == nil && isMygoRoot(abs) {
			return abs, nil
		}
	}
	return "", errors.New("cannot locate mygo module (no mygo/go.mod above the working directory): pass --root DIR")
}

// locateMygoRoot walks start and its parents for the mygo module root.
func locateMygoRoot(start string) (string, bool) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	for {
		if isMygoRoot(dir) {
			return dir, true
		}
		if isMygoRoot(filepath.Join(dir, "mygo")) {
			return filepath.Join(dir, "mygo"), true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// isMygoRoot reports whether dir declares the mygo module.
func isMygoRoot(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module") {
			fields := strings.Fields(line)
			return len(fields) == 2 && fields[1] == "github.com/version-fox/vfox-plus/mygo"
		}
	}
	return false
}
