package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gorazana/core/internal/clioutput"
)

func (c *console) nativePackagingPreflight(ctx context.Context, dir, target, arch string) error {
	info, err := os.Lstat(filepath.Join(dir, nativeTaskfile))
	if os.IsNotExist(err) || err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("native target is not installed; run gorazana add native")
	}
	if err != nil {
		return fmt.Errorf("inspect installed Native taskfile: %w", err)
	}
	manager, err := appManager(dir)
	if err != nil {
		return err
	}
	return c.diagnoseNativePackaging(nativeDoctorProbeIn(ctx, dir), runtime.GOOS, runtime.GOARCH, manager, target, arch)
}

func (c *console) diagnoseNativePackaging(run probe, hostOS, hostArch, manager, target, arch string) error {
	spec, ok := nativePackageTarget(target)
	if !ok {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return fmt.Errorf("Native package target must be linux, darwin, windows, android or ios")
	}
	if !slices.Contains(spec.hosts, hostOS+"/"+hostArch) || !slices.Contains(spec.architectures, arch) || !spec.experimental && hostArch != arch {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return fmt.Errorf("Native %s/%s cannot be packaged on host %s/%s; use a supported host (%s) and target architecture (%s); desktop packages require the matching host architecture", target, arch, hostOS, hostArch, strings.Join(spec.hosts, ", "), strings.Join(spec.architectures, ", "))
	}

	// Mobile targets share the common pinned tools, but do not compile the
	// desktop GTK/WebKit runtime. Keep the existing dev/doctor path separate.
	commonErr := c.diagnoseFor(run, hostOS, manager, false)
	failures := 0
	check := func(name, detail, fix string, ok bool) bool {
		if ok {
			fmt.Fprintf(c.out, "%s %-21s %s\n", c.style("✓", "2"), name, detail)
		} else {
			failures++
			fmt.Fprintf(c.out, "%s %-21s %s\n  Fix: %s\n", c.style("✗", "1"), name, detail, fix)
		}
		return ok
	}
	wailsPath, found := run("wails3")
	info, read := "", false
	if found {
		info, read = run("go", "version", "-m", wailsPath)
	}
	wailsFix := "Run go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0 and add its Go bin directory to PATH."
	if hostOS == "linux" {
		wailsFix = "To build the Wails CLI on Linux, first install a C compiler, pkg-config, libgtk-4-dev and libwebkitgtk-6.0-dev (Debian/Ubuntu), or your distribution's equivalents. " + wailsFix
	}
	check("Wails", "required v3.0.0", wailsFix, found && read && pinnedWails(info))

	xcodeFix := "Install and select Xcode command-line tools with xcode-select --install; ensure xcrun finds the selected Xcode tools."
	switch target {
	case "linux":
		cgo, ok := run("go", "env", "CGO_ENABLED")
		check("CGO", cgo, "Install a C compiler (build-essential on Debian/Ubuntu); packaging enables CGO for the host build.", ok && cgo == "1")
		compiler, ok := run("cc")
		check("C compiler", compiler, "Install a C compiler and add cc to PATH (build-essential on Debian/Ubuntu).", ok && compiler != "")
		gtk, ok := run("pkg-config", "--modversion", "gtk4")
		check("GTK 4", gtk, "Install pkg-config and libgtk-4-dev (Debian/Ubuntu), or the GTK 4 development package for your distribution.", ok && gtk != "")
		webkit, ok := run("pkg-config", "--modversion", "webkitgtk-6.0")
		check("WebKitGTK 6", webkit, "Install pkg-config and libwebkitgtk-6.0-dev (Debian/Ubuntu), or the WebKitGTK 6 development package for your distribution.", ok && webkit != "")
	case "windows":
		nsis, ok := run("makensis")
		check("NSIS", nsis, "Install NSIS and add its installation directory containing makensis.exe to PATH.", ok && nsis != "")
	case "darwin", "ios":
		if target == "ios" {
			xcodeFix = "Install full Xcode and its iPhone Simulator platform, then run sudo xcode-select --switch /Applications/Xcode.app/Contents/Developer and complete Xcode's first-launch setup."
			sdk, ok := run("xcrun", "--sdk", "iphonesimulator", "--show-sdk-path")
			check("iPhone Simulator SDK", sdk, xcodeFix, ok && nativeDoctorDirectory(sdk) && !strings.ContainsAny(sdk, "\"\r\n"))
			for _, name := range []string{"ibtool", "actool"} {
				tool, ok := run("xcrun", "--find", name)
				check(name, tool, xcodeFix, ok && tool != "")
			}
		} else {
			tool, ok := run("hdiutil")
			check("hdiutil", tool, xcodeFix, ok && tool != "")
		}
		clang, ok := run("xcrun", "--find", "clang")
		check("Apple clang", clang, xcodeFix, ok && clang != "")
		for _, name := range []string{"codesign", "/usr/libexec/PlistBuddy"} {
			tool, ok := run(name)
			check(filepath.Base(name), tool, xcodeFix, ok && tool != "")
		}
	case "android":
		sdk := os.Getenv("ANDROID_HOME")
		if sdk == "" {
			sdk = os.Getenv("ANDROID_SDK_ROOT")
		}
		if check("Android SDK", sdk, "Install Android SDK command-line tools and set ANDROID_HOME (or ANDROID_SDK_ROOT) to its absolute directory.", nativeDoctorDirectory(sdk)) {
			platform := filepath.Join(sdk, "platforms", "android-35", "android.jar")
			check("Android platform 35", platform, `Run sdkmanager "platforms;android-35" using the selected Android SDK.`, nativeDoctorFile(platform))
			signer := nativeDoctorBuildTool(sdk, "apksigner")
			check("APK signer", signer, `Run sdkmanager "build-tools;35.0.0" using the selected Android SDK; apksigner must be installed.`, signer != "")
			ndk := os.Getenv("ANDROID_NDK_HOME")
			if ndk == "" {
				versions := nativeDoctorVersions(filepath.Join(sdk, "ndk"))
				if len(versions) != 0 {
					ndk = filepath.Join(sdk, "ndk", versions[len(versions)-1])
				}
			}
			ndkFix := "Install the Android NDK (Side by side) with Android Studio or sdkmanager and set ANDROID_NDK_HOME to its absolute directory, or install it under the selected SDK's ndk directory."
			if check("Android NDK", ndk, ndkFix, nativeDoctorDirectory(ndk)) {
				host := "linux-x86_64"
				if hostOS == "darwin" {
					host = "darwin-x86_64"
				}
				compiler := "aarch64-linux-android21-clang"
				if arch == "amd64" {
					compiler = "x86_64-linux-android21-clang"
				}
				cc := filepath.Join(ndk, "toolchains", "llvm", "prebuilt", host, "bin", compiler)
				check("NDK C/C++ compiler", cc, "Reinstall the selected Android NDK for this host, or set ANDROID_NDK_HOME to a complete installation containing the target clang and clang++ drivers.", nativeDoctorFile(cc) && nativeDoctorFile(cc+"++"))
			}
		}
		java, javaReady := "java", true
		if javaHome := os.Getenv("JAVA_HOME"); javaHome != "" {
			java = filepath.Join(javaHome, "bin", "java")
			javaReady = filepath.IsAbs(javaHome) && nativeDoctorFile(java)
		}
		version, ok := "", false
		if javaReady {
			version, ok = run(java, "--version")
		}
		major := nativeDoctorJavaMajor(version, false)
		jdkReady := ok && major != ""
		if jdkReady {
			// The PATH entry can be an alternatives link or macOS launcher.
			// Ask that runtime for its installation instead of using an
			// unrelated javac that happens to appear elsewhere on PATH.
			settings, found := run(java, "-XshowSettings:properties", "-version")
			home := nativeDoctorJavaHome(settings)
			javac := filepath.Join(home, "bin", "javac")
			jdkReady = found && nativeDoctorDirectory(home) && nativeDoctorFile(javac)
			if jdkReady {
				compilerVersion, found := run(javac, "--version")
				jdkReady = found && nativeDoctorJavaMajor(compilerVersion, true) == major
			}
		}
		check("Android JDK", version, "Install a complete JDK 17 or 21 with java and javac from the same installation, then set JAVA_HOME to its absolute directory (or select its java on PATH when JAVA_HOME is unset).", jdkReady)
	}
	if failures != 0 {
		return errors.Join(commonErr, fmt.Errorf("%d Native %s packaging environment checks require attention", failures, target))
	}
	return commonErr
}

// Probe in the app directory with the same host environment that starts the
// packaging helper. Inherited target/compiler settings must not produce a
// misleading doctor result or make the Go tool try to run another toolchain.
func nativeDoctorProbeIn(ctx context.Context, dir string) probe {
	return func(name string, args ...string) (string, bool) {
		if len(args) == 0 {
			path, err := exec.LookPath(name)
			return path, err == nil
		}
		// A cold JVM may need more than the ordinary tool-probe budget on
		// busy hosts. Keep the probe bounded and honor the caller's deadline.
		timeout := 10 * time.Second
		if len(args) == 2 && args[0] == "-XshowSettings:properties" && args[1] == "-version" {
			timeout = 30 * time.Second
		}
		probeCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		argv := append([]string{name}, args...)
		if name == "npm" || name == "pnpm" {
			argv = managerArgv(name, args...)
		}
		cmd := clioutput.CommandContext(probeCtx, argv[0], argv[1:]...)
		cmd.Dir = dir
		cmd.Env = append(nativePackagingEnvironment(cmd.Environ(), ""), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GH_PROMPT_DISABLED=1")
		var data []byte
		var err error
		if len(args) == 2 && args[0] == "-XshowSettings:properties" && args[1] == "-version" {
			// Java writes runtime properties to stderr even on success.
			data, err = cmd.CombinedOutput()
		} else {
			data, err = cmd.Output()
		}
		return strings.TrimSpace(string(data)), err == nil
	}
}

func nativeDoctorDirectory(name string) bool {
	if !filepath.IsAbs(name) {
		return false
	}
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func nativeDoctorFile(name string) bool {
	// SDK compiler drivers can be symlinks to the installed clang executable.
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

// Match Native's numeric directory ordering. Checking a different NDK or
// build-tools version could report success while the fixed recipe fails.
func nativeDoctorVersions(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var versions []string
	for _, entry := range entries {
		if entry.IsDir() {
			versions = append(versions, entry.Name())
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		left, right := strings.Split(versions[i], "."), strings.Split(versions[j], ".")
		for index := 0; index < len(left) && index < len(right); index++ {
			l, _ := strconv.Atoi(left[index])
			r, _ := strconv.Atoi(right[index])
			if l != r {
				return l < r
			}
		}
		return len(left) < len(right)
	})
	return versions
}

func nativeDoctorBuildTool(sdk, name string) string {
	versions := nativeDoctorVersions(filepath.Join(sdk, "build-tools"))
	for index := len(versions) - 1; index >= 0; index-- {
		candidate := filepath.Join(sdk, "build-tools", versions[index], name)
		if nativeDoctorFile(candidate) {
			return candidate
		}
	}
	return ""
}

func nativeDoctorJavaHome(output string) string {
	for _, line := range strings.Split(output, "\n") {
		name, value, found := strings.Cut(strings.TrimSpace(line), " = ")
		if found && name == "java.home" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func nativeDoctorJavaMajor(output string, compiler bool) string {
	fields := strings.Fields(output)
	if len(fields) < 2 || compiler && fields[0] != "javac" || !compiler && fields[0] != "java" && fields[0] != "openjdk" {
		return ""
	}
	fields = fields[1:]
	if fields[0] == "version" {
		fields = fields[1:]
	}
	if len(fields) == 0 {
		return ""
	}
	version := strings.Trim(fields[0], `"`)
	major := strings.FieldsFunc(version, func(r rune) bool { return r == '.' || r == '-' || r == '+' })
	if len(major) != 0 && (major[0] == "17" || major[0] == "21") {
		return major[0]
	}
	return ""
}
