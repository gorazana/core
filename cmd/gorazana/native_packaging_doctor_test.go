package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func nativeDoctorProbeFixture(t *testing.T) map[string]string {
	t.Helper()
	values := map[string]string{
		"go env GOVERSION": "go1.26.11", "node --version": "v22.23.5", "npm --version": "10.9.4", "pnpm --version": "10.11.0",
		"git --version": "git version 2.45", "tygo": "/tools/tygo", "go env GOPRIVATE": "",
		"git ls-remote --exit-code https://github.com/gorazana/core.git HEAD": "public repository",
		"wails3": "/tools/wails3", "go version -m /tools/wails3": "path\tgithub.com/wailsapp/wails/v3/cmd/wails3\nmod\tgithub.com/wailsapp/wails/v3\tv3.0.0\th1:fixture",
		"go env CGO_ENABLED": "1", "cc": "/tools/cc", "pkg-config --modversion gtk4": "4.14.5", "pkg-config --modversion webkitgtk-6.0": "2.44.2",
		"makensis": "/tools/makensis", "codesign": "/tools/codesign", "hdiutil": "/tools/hdiutil", "/usr/libexec/PlistBuddy": "/usr/libexec/PlistBuddy",
		"xcrun --find clang": "/tools/clang", "xcrun --find ibtool": "/tools/ibtool", "xcrun --find actool": "/tools/actool",
		"java --version": "openjdk 21.0.8 2025-07-15\nOpenJDK Runtime Environment\n",
		`reg query HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock /v AllowDevelopmentWithoutDevLicense`: "AllowDevelopmentWithoutDevLicense REG_DWORD 0x1",
	}
	nativeDoctorJDKFixture(t, values, "java", "21")
	return values
}

func nativeDoctorJDKFixture(t *testing.T, values map[string]string, java, major string) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "runtime JDK")
	if filepath.IsAbs(java) {
		home = filepath.Dir(filepath.Dir(java))
	}
	for _, name := range []string{"java", "javac"} {
		path := filepath.Join(home, "bin", name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("JDK fixture"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	values[java+" --version"] = "openjdk " + major + ".0.8"
	values[java+" -XshowSettings:properties -version"] = "Property settings:\n    java.home = " + home + "\n    java.version = " + major + ".0.8\n"
	values[filepath.Join(home, "bin", "javac")+" --version"] = "javac " + major + ".0.8"
	return home
}

func nativeDoctorProbe(values map[string]string, calls *[]string) probe {
	return func(name string, args ...string) (string, bool) {
		key := strings.Join(append([]string{name}, args...), " ")
		*calls = append(*calls, key)
		value, ok := values[key]
		return value, ok
	}
}

func nativeDoctorSDKFixture(t *testing.T) string {
	t.Helper()
	sdk := filepath.Join(t.TempDir(), "Android SDK with spaces")
	write := func(relative string) {
		name := filepath.Join(sdk, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("SDK fixture"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write("platforms/android-35/android.jar")
	write("build-tools/35.0.0/apksigner")
	for _, version := range []string{"9.0.0", "27.0.0", "29.0.0"} {
		for _, host := range []string{"linux-x86_64", "darwin-x86_64"} {
			for _, compiler := range []string{"aarch64-linux-android21-clang", "x86_64-linux-android21-clang"} {
				write("ndk/" + version + "/toolchains/llvm/prebuilt/" + host + "/bin/" + compiler)
				write("ndk/" + version + "/toolchains/llvm/prebuilt/" + host + "/bin/" + compiler + "++")
			}
		}
	}
	t.Setenv("ANDROID_HOME", sdk)
	t.Setenv("ANDROID_SDK_ROOT", "")
	t.Setenv("ANDROID_NDK_HOME", "")
	t.Setenv("JAVA_HOME", "")
	return sdk
}

func TestNativePackagingDoctorMobileUsesItsOwnSDK(t *testing.T) {
	for _, target := range []string{"android", "ios"} {
		t.Run(target, func(t *testing.T) {
			nativeDoctorSDKFixture(t)
			values := nativeDoctorProbeFixture(t)
			iOSSDK := filepath.Join(t.TempDir(), "iPhoneSimulator.sdk")
			if err := os.Mkdir(iOSSDK, 0755); err != nil {
				t.Fatal(err)
			}
			values["xcrun --sdk iphonesimulator --show-sdk-path"] = iOSSDK
			delete(values, "pkg-config --modversion gtk4")
			delete(values, "pkg-config --modversion webkitgtk-6.0")
			delete(values, "go env CGO_ENABLED")
			delete(values, "cc")
			host, hostArch := "linux", "amd64"
			if target == "ios" {
				host, hostArch = "darwin", "arm64"
			}
			var output bytes.Buffer
			var calls []string
			c := console{out: &output}
			if err := c.diagnoseNativePackaging(nativeDoctorProbe(values, &calls), host, hostArch, "pnpm", target, "arm64"); err != nil {
				t.Fatalf("valid %s toolchain failed: %v\n%s", target, err, &output)
			}
			for _, call := range calls {
				if strings.HasPrefix(call, "pkg-config ") || call == "go env CGO_ENABLED" || call == "npm --version" {
					t.Fatalf("mobile preflight used unrelated desktop/manager probe %q", call)
				}
			}
			if !strings.Contains(strings.Join(calls, "\n"), "pnpm --version") || !strings.Contains(output.String(), "Wails") {
				t.Fatalf("common manager/Wails checks were omitted: %v\n%s", calls, &output)
			}
		})
	}
}

func TestNativePackagingDoctorAndroidFailuresHaveRepairs(t *testing.T) {
	for _, test := range []struct {
		name, fix string
		change    func(*testing.T, string, map[string]string)
	}{
		{"SDK root", "ANDROID_HOME", func(t *testing.T, _ string, _ map[string]string) { t.Setenv("ANDROID_HOME", "") }},
		{"relative SDK", "absolute", func(t *testing.T, _ string, _ map[string]string) { t.Setenv("ANDROID_HOME", "relative-sdk") }},
		{"platform 35", "platforms;android-35", func(t *testing.T, sdk string, _ map[string]string) {
			if err := os.Remove(filepath.Join(sdk, "platforms", "android-35", "android.jar")); err != nil {
				t.Fatal(err)
			}
		}},
		{"APK signer", "apksigner", func(t *testing.T, sdk string, _ map[string]string) {
			if err := os.RemoveAll(filepath.Join(sdk, "build-tools")); err != nil {
				t.Fatal(err)
			}
		}},
		{"NDK", "ANDROID_NDK_HOME", func(t *testing.T, sdk string, _ map[string]string) {
			if err := os.RemoveAll(filepath.Join(sdk, "ndk")); err != nil {
				t.Fatal(err)
			}
		}},
		{"relative NDK", "ANDROID_NDK_HOME", func(t *testing.T, _ string, _ map[string]string) { t.Setenv("ANDROID_NDK_HOME", "relative-ndk") }},
		{"compiler", "NDK", func(t *testing.T, sdk string, _ map[string]string) {
			if err := os.Remove(filepath.Join(sdk, "ndk", "29.0.0", "toolchains", "llvm", "prebuilt", "linux-x86_64", "bin", "aarch64-linux-android21-clang")); err != nil {
				t.Fatal(err)
			}
		}},
		{"JDK version", "JDK 17 or 21", func(_ *testing.T, _ string, v map[string]string) { v["java --version"] = "openjdk 23.0.1" }},
		{"pinned Wails", "wails3@v3.0.0", func(_ *testing.T, _ string, v map[string]string) {
			v["go version -m /tools/wails3"] = strings.Replace(v["go version -m /tools/wails3"], "v3.0.0", "v3.0.1", 1)
		}},
		{"Wails Linux installation", "libgtk-4-dev", func(_ *testing.T, _ string, v map[string]string) { delete(v, "wails3") }},
		{"minimum common Go", "Go 1.26.11 or newer", func(_ *testing.T, _ string, v map[string]string) { v["go env GOVERSION"] = "go1.26.10" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			sdk := nativeDoctorSDKFixture(t)
			values := nativeDoctorProbeFixture(t)
			test.change(t, sdk, values)
			var output bytes.Buffer
			var calls []string
			c := console{out: &output}
			err := c.diagnoseNativePackaging(nativeDoctorProbe(values, &calls), "linux", "amd64", "npm", "android", "arm64")
			if err == nil || !strings.Contains(output.String(), test.fix) {
				t.Fatalf("missing %s did not fail with repair: %v\n%s", test.name, err, &output)
			}
		})
	}
}

func TestNativePackagingDoctorAndroidMatchesRecipeSelection(t *testing.T) {
	sdk := nativeDoctorSDKFixture(t)
	// ANDROID_SDK_ROOT is used only when ANDROID_HOME is absent, and an
	// explicitly selected older NDK must not be replaced by the newest one.
	t.Setenv("ANDROID_HOME", "")
	t.Setenv("ANDROID_SDK_ROOT", sdk)
	t.Setenv("ANDROID_NDK_HOME", filepath.Join(sdk, "ndk", "27.0.0"))
	if err := os.MkdirAll(filepath.Join(sdk, "build-tools", "36.0.0"), 0755); err != nil {
		t.Fatal(err)
	}
	values := nativeDoctorProbeFixture(t)
	nativeDoctorJDKFixture(t, values, "java", "17")
	var output bytes.Buffer
	var calls []string
	c := console{out: &output}
	if err := c.diagnoseNativePackaging(nativeDoctorProbe(values, &calls), "linux", "amd64", "npm", "android", "amd64"); err != nil {
		t.Fatalf("supported fallback failed: %v\n%s", err, &output)
	}
	for _, detail := range []string{"27.0.0", "x86_64-linux-android21-clang", "35.0.0"} {
		if !strings.Contains(output.String(), detail) {
			t.Fatalf("doctor did not check recipe-selected tool %q:\n%s", detail, &output)
		}
	}
}

func TestNativePackagingDoctorUsesGradlesSelectedJDK(t *testing.T) {
	nativeDoctorSDKFixture(t)
	javaHome := filepath.Join(t.TempDir(), "selected JDK")
	java := filepath.Join(javaHome, "bin", "java")
	if err := os.MkdirAll(filepath.Dir(java), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(java, []byte("JDK fixture"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JAVA_HOME", javaHome)
	values := nativeDoctorProbeFixture(t)
	nativeDoctorJDKFixture(t, values, java, "17")
	values[java+" --version"] = "openjdk 23.0.1"
	var output bytes.Buffer
	var calls []string
	c := console{out: &output}
	if err := c.diagnoseNativePackaging(nativeDoctorProbe(values, &calls), "linux", "amd64", "npm", "android", "arm64"); err == nil || !strings.Contains(output.String(), "JDK 17 or 21") {
		t.Fatalf("PATH Java hid an unsupported JAVA_HOME selection: %v\n%s", err, &output)
	}
	values["java --version"] = "openjdk 23.0.1"
	values[java+" --version"] = "openjdk 17.0.12"
	output.Reset()
	if err := c.diagnoseNativePackaging(nativeDoctorProbe(values, &calls), "linux", "amd64", "npm", "android", "arm64"); err != nil {
		t.Fatalf("supported JAVA_HOME selection was ignored: %v\n%s", err, &output)
	}
	for _, call := range calls {
		if call == "java --version" {
			t.Fatal("doctor probed a PATH JDK that Gradle will not use")
		}
	}
}

func TestNativePackagingDoctorRequiresTheSelectedJDKCompiler(t *testing.T) {
	for _, mode := range []string{"JRE without compiler", "unrelated PATH compiler", "compiler version mismatch", "missing runtime location"} {
		t.Run(mode, func(t *testing.T) {
			nativeDoctorSDKFixture(t)
			values := nativeDoctorProbeFixture(t)
			home := nativeDoctorJDKFixture(t, values, "java", "21")
			javac := filepath.Join(home, "bin", "javac")
			switch mode {
			case "JRE without compiler", "unrelated PATH compiler":
				if err := os.Remove(javac); err != nil {
					t.Fatal(err)
				}
				delete(values, javac+" --version")
				if mode == "unrelated PATH compiler" {
					values["javac --version"] = "javac 21.0.8"
				}
			case "compiler version mismatch":
				values[javac+" --version"] = "javac 17.0.8"
			case "missing runtime location":
				delete(values, "java -XshowSettings:properties -version")
			}
			var output bytes.Buffer
			var calls []string
			c := console{out: &output}
			if err := c.diagnoseNativePackaging(nativeDoctorProbe(values, &calls), "linux", "amd64", "npm", "android", "arm64"); err == nil || !strings.Contains(output.String(), "javac") {
				t.Fatalf("incomplete or mismatched JDK passed without compiler repair: %v\n%s", err, &output)
			}
			for _, call := range calls {
				if call == "javac --version" {
					t.Fatal("doctor accepted a compiler from an unrelated PATH installation")
				}
			}
		})
	}
}

func TestNativePackagingDoctorReadsJavaSettingsFromStderr(t *testing.T) {
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("this stream check requires a host Java runtime")
	}
	output, ok := nativeDoctorProbeIn(context.Background(), t.TempDir())("java", "-XshowSettings:properties", "-version")
	if !ok || !strings.Contains(output, "java.home = ") {
		t.Fatalf("Java's runtime-location settings on stderr were lost (command succeeded: %t): %q", ok, output)
	}
}

func TestNativePackagingDoctorAppleAndDesktopPrerequisites(t *testing.T) {
	for _, test := range []struct{ target, host, hostArch, arch, missing, fix string }{
		{"linux", "linux", "amd64", "amd64", "pkg-config --modversion gtk4", "libgtk-4-dev"},
		{"linux", "linux", "amd64", "amd64", "pkg-config --modversion webkitgtk-6.0", "libwebkitgtk-6.0-dev"},
		{"linux", "linux", "amd64", "amd64", "cc", "C compiler"},
		{"windows", "windows", "amd64", "amd64", "makensis", "NSIS"},
		{"darwin", "darwin", "arm64", "arm64", "hdiutil", "Xcode"},
		{"darwin", "darwin", "arm64", "arm64", "codesign", "Xcode"},
		{"ios", "darwin", "arm64", "arm64", "xcrun --sdk iphonesimulator --show-sdk-path", "iPhone Simulator"},
		{"ios", "darwin", "arm64", "arm64", "xcrun --find clang", "Xcode"},
		{"ios", "darwin", "arm64", "arm64", "xcrun --find ibtool", "Xcode"},
		{"ios", "darwin", "arm64", "arm64", "xcrun --find actool", "Xcode"},
	} {
		t.Run(test.target+"/"+test.missing, func(t *testing.T) {
			values := nativeDoctorProbeFixture(t)
			values["xcrun --sdk iphonesimulator --show-sdk-path"] = t.TempDir()
			var output bytes.Buffer
			var calls []string
			c := console{out: &output}
			if err := c.diagnoseNativePackaging(nativeDoctorProbe(values, &calls), test.host, test.hostArch, "npm", test.target, test.arch); err != nil {
				t.Fatalf("complete target failed: %v\n%s", err, &output)
			}
			delete(values, test.missing)
			output.Reset()
			if err := c.diagnoseNativePackaging(nativeDoctorProbe(values, &calls), test.host, test.hostArch, "npm", test.target, test.arch); err == nil || !strings.Contains(output.String(), test.fix) {
				t.Fatalf("missing target prerequisite was accepted or lacked fix: %v\n%s", err, &output)
			}
		})
	}
}

func TestNativePackagingDoctorRejectsUnsupportedHostsBeforeToolProbes(t *testing.T) {
	for _, test := range []struct{ host, hostArch, target, arch string }{
		{"linux", "amd64", "windows", "amd64"},
		{"linux", "amd64", "linux", "arm64"},
		{"windows", "amd64", "android", "arm64"},
		{"linux", "arm64", "android", "arm64"},
		{"darwin", "amd64", "ios", "arm64"},
		{"darwin", "arm64", "ios", "amd64"},
	} {
		var output bytes.Buffer
		c := console{out: &output}
		run := func(string, ...string) (string, bool) {
			t.Fatal("unsupported host reached tool execution")
			return "", false
		}
		if err := c.diagnoseNativePackaging(run, test.host, test.hostArch, "npm", test.target, test.arch); err == nil || !strings.Contains(err.Error(), "host") {
			t.Fatalf("unsupported host accepted without guidance: %+v %v", test, err)
		}
	}
}

func TestNativePackagingPreflightRequiresInstalledTarget(t *testing.T) {
	root := t.TempDir()
	var output bytes.Buffer
	c := console{out: &output}
	if err := c.nativePackagingPreflight(context.Background(), root, "android", "arm64"); err == nil || !strings.Contains(err.Error(), "gorazana add native") {
		t.Fatalf("missing target lacks install command: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "Taskfile.native.yml"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := c.nativePackagingPreflight(context.Background(), root, "android", "arm64"); err == nil || !strings.Contains(err.Error(), "gorazana add native") {
		t.Fatalf("directory accepted as installed taskfile: %v", err)
	}
}

func TestNativePackagingPreflightReadsTheApplicationManager(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{"Taskfile.native.yml": "version: '3'\n", "package.json": `{"packageManager":"bun@1.2.3"}`} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	// A rejected application choice must fail before executing tools. An empty
	// search path also prevents a regression from using the real host network.
	t.Setenv("PATH", t.TempDir())
	var output bytes.Buffer
	c := console{out: &output}
	if err := c.nativePackagingPreflight(context.Background(), root, runtime.GOOS, runtime.GOARCH); err == nil || !strings.Contains(err.Error(), "bun") {
		t.Fatalf("unsupported app manager was ignored: %v\n%s", err, &output)
	}
}

func TestNativePackagingDoctorProbesTheHostGoEnvironment(t *testing.T) {
	root := filepath.Join(t.TempDir(), "doctor application with spaces")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/native-doctor\n\ngo 1.26.11\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"GOOS", "GOARCH", "GOENV", "GOFLAGS", "GOWORK"} {
		t.Setenv(key, "foreign-build-setting")
	}
	t.Setenv("GOTOOLCHAIN", "auto")
	run := nativeDoctorProbeIn(context.Background(), root)
	value, ok := run("go", "env", "GOOS", "GOARCH", "GOENV", "GOTOOLCHAIN", "GOWORK")
	// go env renders a disabled GOENV as an empty filename, not "off".
	want := strings.Join([]string{runtime.GOOS, runtime.GOARCH, "", "local", "off"}, "\n")
	if !ok || strings.ReplaceAll(value, "\r\n", "\n") != want {
		t.Fatalf("doctor selected foreign Go settings: %t %q, want %q", ok, value, want)
	}
	mod, ok := run("go", "env", "GOMOD")
	if !ok || filepath.Clean(mod) != filepath.Join(root, "go.mod") {
		t.Fatalf("doctor probed outside the application: %t %q", ok, mod)
	}
}
