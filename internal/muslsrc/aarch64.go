package muslsrc

import (
	"strings"
)

// aarch64.go: what the musl build knows of AArch64.

// AArch64 is the only port so far.
var AArch64 = &Port{Arch: Arch, first: true, asm: asmExceptions, exports: SharedExports}

// Arch is the architecture of the functions of the package that are not a Port's.
const Arch = "aarch64"

const (
	// LoaderName is the file name of musl's loader, a link to libc.so.
	LoaderName    = "ld-musl-" + Arch + ".so.1"
	DefaultLoader = "/lib/" + LoaderName
)

const (
	reasonPrimitive = "arch primitive: gaston's linker emits the body (plan E2/D4)"
	reasonMemops    = "assembled: several times as fast as the generic C file"
	reasonDynamic   = "of the shared library, where gaston's linker emits it (SharedSources); the generic static C file is built"
)

// asmExceptions are the assembly files and the C files with inline asm (Port.asm).
var asmExceptions = withMath(map[string]asmException{
	"crt/aarch64/crti.s":                     {LinkerEmitted, false, reasonPrimitive},
	"crt/aarch64/crtn.s":                     {LinkerEmitted, false, reasonPrimitive},
	"src/fenv/aarch64/fenv.s":                {LinkerEmitted, false, reasonPrimitive},
	"src/process/aarch64/vfork.s":            {LinkerEmitted, false, reasonPrimitive},
	"src/setjmp/aarch64/longjmp.s":           {LinkerEmitted, false, reasonPrimitive},
	"src/setjmp/aarch64/setjmp.s":            {LinkerEmitted, false, reasonPrimitive},
	"src/signal/aarch64/restore.s":           {LinkerEmitted, false, reasonPrimitive},
	"src/signal/aarch64/sigsetjmp.s":         {LinkerEmitted, false, reasonPrimitive},
	"src/thread/aarch64/__set_thread_area.s": {LinkerEmitted, false, reasonPrimitive},
	"src/thread/aarch64/__unmapself.s":       {LinkerEmitted, false, reasonPrimitive},
	"src/thread/aarch64/clone.s":             {LinkerEmitted, false, reasonPrimitive},
	"src/thread/aarch64/syscall_cp.s":        {LinkerEmitted, false, reasonPrimitive},
	"src/string/aarch64/memcpy.S":            {Build, false, reasonMemops},
	"src/string/aarch64/memset.S":            {Build, false, reasonMemops},
	"src/ldso/aarch64/dlsym.s":               {LinkerEmitted, true, reasonDynamic},
	"src/ldso/aarch64/tlsdesc.s":             {LinkerEmitted, true, reasonDynamic},
})

// mathStems are the functions of src/math/aarch64, in sorted order.
var mathStems = []string{
	"ceil", "fabs", "floor", "fma", "fmax", "fmin", "llrint", "llround", "lrint", "lround",
	"nearbyint", "rint", "round", "sqrt", "trunc",
}

// withMath adds src/math/aarch64, one inline asm per function, to m.
func withMath(m map[string]asmException) map[string]asmException {
	for _, fn := range mathStems {
		for _, suffix := range []string{"", "f"} {
			m["src/math/aarch64/"+fn+suffix+".c"] = asmException{LinkerEmitted, false, reasonPrimitive}
		}
	}
	return m
}

// SharedExports are the functions of libc.so that the linker supplies and that
// programs can use: those that musl has in assembly and does not hide.
var SharedExports = append(strings.Fields(`setjmp _setjmp __setjmp longjmp _longjmp sigsetjmp __sigsetjmp
	vfork dlsym fegetround fetestexcept feclearexcept feraiseexcept fegetenv fesetenv _dlstart`), mathFunctions()...)

// mathFunctions names the functions of src/math/aarch64.
func mathFunctions() []string {
	out := make([]string, 0, 2*len(mathStems))
	for _, fn := range mathStems {
		out = append(out, fn, fn+"f")
	}
	return out
}
