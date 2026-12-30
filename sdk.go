package main

import (
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// sdk.go: the headers of a program for macOS (GAST-147).
//
// The C library of macOS is in the system, and its headers are in the SDK
// that comes with Xcode or its command line tools. A compiler adds the few
// headers that are its own to give, <stdarg.h> and the like, and those come
// before the SDK's, as clang's do. gaston's are in macos/include and in this
// program; the ones that say nothing of a system are those it has for Linux.

// macSDK is what the command found of the SDK of macOS.
type macSDK struct {
	dir     string    // "" if none was found
	version osVersion // of the SDK, the zero version if it does not say
	looked  []string  // where it was looked for, for the message
	// own is whether the headers of the compiler itself are there: not with
	// -nostdinc, which takes the SDK's away too.
	own        bool
	frameworks []string // directories of frameworks: those of -F, then the SDK's
}

// macHeaders is the SDK of the command. chooseTarget sets it.
var macHeaders macSDK

// sdkDefault is where the command line tools put the SDK.
const sdkDefault = "/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk"

// isSDK reports whether dir looks like an SDK: it has the headers of C.
func isSDK(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "usr", "include"))
	return err == nil && info.IsDir()
}

// findMacSDK looks for the SDK: what -isysroot names, then $SDKROOT, then
// what xcrun says on a Mac, then the place of the command line tools. One
// that is named and is not there is an error; none at all is not, since a
// program that includes no header of the system needs none.
func findMacSDK(isysroot string) (macSDK, error) {
	var sdk macSDK
	try := func(what, dir string) bool {
		sdk.looked = append(sdk.looked, what)
		if dir == "" || !isSDK(dir) {
			return false
		}
		sdk.dir = dir
		sdk.version = sdkVersion(dir)
		return true
	}
	if isysroot != "" {
		if !try("-isysroot", isysroot) {
			return sdk, fmt.Errorf("-isysroot %s: no SDK of macOS is there (it has no usr/include)", isysroot)
		}
		return sdk, nil
	}
	if env := os.Getenv("SDKROOT"); env != "" {
		if !try("$SDKROOT", env) {
			return sdk, fmt.Errorf("SDKROOT=%s: no SDK of macOS is there (it has no usr/include)", env)
		}
		return sdk, nil
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("xcrun", "--sdk", "macosx", "--show-sdk-path").Output(); err == nil {
			if try("xcrun --show-sdk-path", strings.TrimSpace(string(out))) {
				return sdk, nil
			}
		} else {
			sdk.looked = append(sdk.looked, "xcrun --show-sdk-path")
		}
	}
	try(sdkDefault, sdkDefault)
	return sdk, nil
}

// sdkVersion reads the version of an SDK from its SDKSettings.json.
func sdkVersion(dir string) osVersion {
	data, err := os.ReadFile(filepath.Join(dir, "SDKSettings.json"))
	if err != nil {
		return osVersion{}
	}
	var settings struct{ Version string }
	if json.Unmarshal(data, &settings) != nil {
		return osVersion{}
	}
	v, err := parseOSVersion(settings.Version)
	if err != nil {
		return osVersion{}
	}
	return v
}

// macRuntimeArchive is the archive of clang's own routines, which the cc of a
// Mac links every program with after the libraries (libclang_rt.osx.a): the
// quotient of two complex numbers is in it, and more that the code of clang
// calls and libSystem has not. It is not in the SDK but in the toolchain
// that the SDK belongs to: with Xcode the SDK is
// <Developer>/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk and the
// toolchain <Developer>/Toolchains/XcodeDefault.xctoolchain; with the command
// line tools the SDK is <tools>/SDKs/MacOSX.sdk and the toolchain <tools>.
// "" where there is none: an SDK that is somewhere else, or no SDK.
func macRuntimeArchive(sdk string) string {
	toolchain := macToolchain(sdk)
	if toolchain == "" {
		return ""
	}
	// The directory has the number of clang's version: the highest, where
	// there are two.
	found, _ := filepath.Glob(filepath.Join(toolchain, "usr/lib/clang/*/lib/darwin/libclang_rt.osx.a"))
	clang := func(archive string) int {
		v, _ := parseOSVersion(filepath.Base(strings.TrimSuffix(archive, "/lib/darwin/libclang_rt.osx.a")))
		return v.number()
	}
	if len(found) == 0 {
		return ""
	}
	return slices.MaxFunc(found, func(a, b string) int { return cmp.Compare(clang(a), clang(b)) })
}

// macToolchain is the toolchain that an SDK belongs to, where Apple's tools
// are; "" where there is no SDK, or the SDK is not in the directory "SDKs"
// of a toolchain: beside an SDK that is anywhere else are the tools of
// anything.
func macToolchain(sdk string) string {
	if sdk == "" {
		return ""
	}
	if abs, err := filepath.Abs(sdk); err == nil {
		sdk = abs
	}
	if real, err := filepath.EvalSymlinks(sdk); err == nil {
		sdk = real // MacOSX.sdk is a link to the directory of a version
	}
	sdks := filepath.Dir(sdk)
	if filepath.Base(sdks) != "SDKs" {
		return ""
	}
	toolchain := filepath.Dir(sdks)
	if developer, ok := strings.CutSuffix(toolchain, "/Platforms/MacOSX.platform/Developer"); ok {
		toolchain = filepath.Join(developer, "Toolchains/XcodeDefault.xctoolchain")
	}
	return toolchain
}

// macTool is the path of one of Apple's tools, as -print-prog-name gives
// it: the tools around the compiler are Apple's on a Mac (ld for what
// libtool has a linker do by itself, ar, nm, strip), and they are in the
// toolchain. "" where it is not there.
func macTool(sdk, name string) string {
	toolchain := macToolchain(sdk)
	if toolchain == "" || name == "" || strings.ContainsRune(name, filepath.Separator) {
		return ""
	}
	if path := filepath.Join(toolchain, "usr/bin", name); isFile(path) {
		return path
	}
	return ""
}

// noSDKHint is added to the message for a header that was not found, when
// that may be because there is no SDK.
func (sdk macSDK) noSDKHint() string {
	if !targetSystem.macos || sdk.dir != "" || !sdk.own {
		return ""
	}
	return "no SDK of macOS was found, which has the headers of the C library: install the command line tools " +
		"(xcode-select --install) or name an SDK with -isysroot; looked at " + strings.Join(sdk.looked, ", ")
}

// includeDirs are the directories of the SDK that #include looks in, after
// the compiler's own headers.
func (sdk macSDK) includeDirs() []string {
	if sdk.dir == "" {
		return nil
	}
	return []string{filepath.Join(sdk.dir, "usr", "include")}
}

// frameworkDirs are where <Name/header.h> is looked for as
// Name.framework/Headers/header.h.
func (sdk macSDK) frameworkDirs() []string {
	dirs := sdk.frameworks
	if sdk.dir != "" {
		dirs = append(dirs[:len(dirs):len(dirs)], filepath.Join(sdk.dir, "System", "Library", "Frameworks"))
	}
	return dirs
}

// frameworkHeader is the file of the header name in a framework, if a
// directory of frameworks has it.
func frameworkHeader(dirs []string, name string) (string, bool) {
	framework, rest, ok := strings.Cut(name, "/")
	if !ok || framework == "" || rest == "" {
		return "", false
	}
	for _, dir := range dirs {
		for _, headers := range []string{"Headers", "PrivateHeaders"} {
			path := filepath.Join(dir, framework+".framework", headers, rest)
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				return path, true
			}
		}
	}
	return "", false
}

//go:embed macos/include/*.h
var macosOwn embed.FS

// macosHeaders are the headers that gaston itself gives a program for macOS,
// by name. Those of macos/include are written for it; the others say nothing
// of a system and are the ones that every target has.
var macosHeaders = func() map[string]string {
	headers := map[string]string{}
	for _, name := range []string{"float.h", "iso646.h", "stdalign.h", "stdbool.h", "stdnoreturn.h", "stdatomic.h", "tgmath.h",
		"arm_neon.h", "arm_acle.h", "arm_fp16.h", "arm_bf16.h"} {
		text, ok := builtinHeaders[name]
		if !ok {
			panic("no built-in header " + name)
		}
		headers[name] = text
	}
	entries, err := macosOwn.ReadDir("macos/include")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		data, err := macosOwn.ReadFile("macos/include/" + e.Name())
		if err != nil {
			panic(err)
		}
		headers[e.Name()] = string(data)
	}
	return headers
}()

// sdkOption takes the options that say where the headers of macOS are. take
// returns the argument after arg.
func (o *options) sdkOption(arg string, take func() (string, error)) (bool, error) {
	t := &o.target
	var err error
	switch {
	case arg == "-isysroot":
		t.isysroot, err = take()
		t.sdkArg = arg
	case strings.HasPrefix(arg, "-isysroot") && len(arg) > len("-isysroot"):
		t.isysroot, t.sdkArg = strings.TrimPrefix(strings.TrimPrefix(arg, "-isysroot"), "="), "-isysroot"
	case arg == "-F" || arg == "-iframework":
		var dir string
		dir, err = take()
		t.frameworks, t.sdkArg = append(t.frameworks, dir), arg
	case strings.HasPrefix(arg, "-iframework"):
		t.frameworks, t.sdkArg = append(t.frameworks, strings.TrimPrefix(arg, "-iframework")), "-iframework"
	case strings.HasPrefix(arg, "-F") && len(arg) > 2:
		t.frameworks, t.sdkArg = append(t.frameworks, arg[2:]), "-F"
	default:
		return o.macDriverOption(arg, take) // macldrive.go
	}
	return true, err
}
