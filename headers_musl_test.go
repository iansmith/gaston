package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

var (
	macroLine = regexp.MustCompile(`(?m)^#define ([A-Za-z]\w*)(\([^)]*\))? ?(.*)$`)
	aliasBody = regexp.MustCompile(`^[A-Za-z_][\w.]*$`)
)

// muslHeader is one default header whose every macro, and the layout of whose
// structures, are musl's.
type muslHeader struct {
	name string
	// The fields of each structure, under the macro that declares it, "" being
	// any mode.
	structs []struct{ guard, name, fields string }
	types   string
	// The macros whose value is the archive's, where that is not musl's.
	archive map[string]string
}

var muslHeaders = []muslHeader{
	{
		name: "fcntl.h",
		structs: []struct{ guard, name, fields string }{
			{"", "flock", "l_type l_whence l_start l_len l_pid"},
			{"_GNU_SOURCE", "file_handle", "handle_bytes handle_type f_handle"},
			{"_GNU_SOURCE", "f_owner_ex", "type pid"},
		},
		types: "off_t pid_t mode_t",
	},
	{
		name:  "unistd.h",
		types: "size_t ssize_t off_t pid_t uid_t gid_t intptr_t useconds_t",
	},
	{
		name: "sys/stat.h",
		structs: []struct{ guard, name, fields string }{
			{"", "stat", "st_dev st_ino st_mode st_nlink st_uid st_gid st_rdev st_size st_blksize st_blocks st_atim st_mtim st_ctim st_atime st_mtime st_ctime"},
			{"", "timespec", "tv_sec tv_nsec"},
			{"_GNU_SOURCE", "statx", "stx_mask stx_blksize stx_attributes stx_nlink stx_uid stx_gid stx_mode stx_ino stx_size stx_blocks stx_attributes_mask stx_atime stx_btime stx_ctime stx_mtime stx_rdev_major stx_rdev_minor stx_dev_major stx_dev_minor"},
			{"_GNU_SOURCE", "statx_timestamp", "tv_sec tv_nsec"},
		},
		types: "dev_t ino_t mode_t nlink_t uid_t gid_t off_t time_t blksize_t blkcnt_t",
	},
	{
		name:  "regex.h",
		types: "regoff_t size_t",
		// The engine of the archive is BSD's (abiProbes compares its layouts).
		archive: map[string]string{"REG_NOSUB": "4", "REG_NEWLINE": "8", "REG_STARTEND": "4"},
	},
	{
		name: "search.h",
		structs: []struct{ guard, name, fields string }{
			{"", "entry", "key data"},
			{"_GNU_SOURCE", "hsearch_data", ""},
			{"_GNU_SOURCE", "qelem", "q_forw q_back q_data"},
		},
		types: "ACTION VISIT size_t",
	},
	{
		name: "getopt.h",
		structs: []struct{ guard, name, fields string }{
			{"", "option", "name has_arg flag val"},
		},
	},
	{name: "strings.h", types: "size_t"},
}

// TestDefaultHeadersAsMusl builds a program which prints each macro that either
// musl's header or the default one defines, and the layout of the structures,
// once with each header, under each feature macro.
func TestDefaultHeadersAsMusl(t *testing.T) {
	if _, err := os.Stat("musl/include"); err != nil {
		t.Skip("no musl source tree in musl/")
	}
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("no gcc")
	}
	requireProgRunner(t)
	bin := driverBin(t)
	muslFlags := []string{"-nostdinc", "-w"}
	for _, inc := range muslsrc.UserIncludeDirs("musl", "third-party/musl/overlay") {
		abs, err := filepath.Abs(inc)
		if err != nil {
			t.Fatal(err)
		}
		muslFlags = append(muslFlags, "-I", abs)
	}
	for _, h := range muslHeaders {
		for _, mode := range [][]string{
			{"-std=c11"}, {"-std=gnu17"},
			{"-std=c11", "-D_POSIX_C_SOURCE=200809L"}, {"-std=c11", "-D_XOPEN_SOURCE=700"},
			{"-std=c11", "-D_DEFAULT_SOURCE"}, {"-std=c11", "-D_GNU_SOURCE"},
			{"-std=c11", "-D_GNU_SOURCE", "-D_LARGEFILE64_SOURCE"},
		} {
			include := "#include <" + h.name + ">\n"
			dir := tree(t, map[string]string{"a.c": include, "empty.c": ""})
			// The macros the header adds, and their bodies.
			macros := func(compiler string, flags []string) map[string][2]string {
				dump := func(file string) map[string][2]string {
					got := runIn(t, dir, compiler, append(slices.Clone(flags), "-E", "-dM", file)...)
					if got.status != 0 {
						t.Fatalf("<%s> %v: %s: %s", h.name, mode, compiler, got.stderr)
					}
					m := map[string][2]string{}
					for _, d := range macroLine.FindAllStringSubmatch(got.stdout, -1) {
						m[d[1]] = [2]string{d[2], strings.TrimSpace(d[3])}
					}
					return m
				}
				m := dump("a.c")
				for name := range dump("empty.c") {
					delete(m, name)
				}
				return m
			}
			musl := macros(gcc, append(slices.Clone(muslFlags), mode...))
			ours := macros(bin, mode)
			all := maps.Clone(musl)
			for name, d := range ours {
				if _, ok := all[name]; !ok {
					all[name] = d
				}
			}
			var src strings.Builder
			src.WriteString(include + "extern int printf(const char *, ...);\nint main(void) {\n")
			for _, name := range slices.Sorted(maps.Keys(all)) {
				args, body := all[name][0], all[name][1]
				fmt.Fprintf(&src, "#ifndef %s\n    printf(\"%s: not a macro\\n\");\n#else\n", name, name)
				switch {
				case args != "":
					// A test of a file's mode.
					fmt.Fprintf(&src, "    for (int m = 0; m < 0200000; m += 010000) printf(\"%s(%%o) %%d\\n\", m, !!%s(m));\n", name, name)
				case aliasBody.MatchString(body):
					// Another name: of a type, a function or a member.
					fmt.Fprintf(&src, "    printf(\"%s is %%s\\n\", AS_TEXT(%s));\n", name, name)
				default:
					fmt.Fprintf(&src, "    printf(\"%s %%ld\\n\", (long)(%s));\n", name, name)
				}
				src.WriteString("#endif\n")
			}
			for _, ty := range strings.Fields(h.types) {
				fmt.Fprintf(&src, "    printf(\"%s %%d %%d\\n\", (int)sizeof(%s), (%s)-1 > 0);\n", ty, ty, ty)
			}
			for _, s := range h.structs {
				if s.guard != "" {
					fmt.Fprintf(&src, "#ifdef %s\n", s.guard)
				}
				// A flexible array member adds nothing to the size.
				fmt.Fprintf(&src, "    printf(\"struct %s %%d\\n\", (int)sizeof(struct %s));\n", s.name, s.name)
				for _, f := range strings.Fields(s.fields) {
					fmt.Fprintf(&src, "    printf(\"%s.%s %%d\\n\", (int)__builtin_offsetof(struct %s, %s));\n", s.name, f, s.name, f)
				}
				if s.guard != "" {
					src.WriteString("#endif\n")
				}
			}
			src.WriteString("    return 0;\n}\n")
			probe := "#define TEXT(x) #x\n#define AS_TEXT(x) TEXT(x)\n" + src.String()
			dir = tree(t, map[string]string{"a.c": probe})
			says := func(compiler string, flags []string) []string {
				t.Helper()
				if got := runIn(t, dir, compiler, append(slices.Clone(flags), "a.c")...); got.status != 0 {
					t.Errorf("<%s> %v: %s: %s", h.name, mode, compiler, got.stderr)
					return nil
				}
				if compiler == bin {
					if got := runIn(t, dir, gcc, "-static", "a.o", "-o", "a"); got.status != 0 {
						t.Errorf("<%s> %v: link: %s", h.name, mode, got.stderr)
						return nil
					}
				}
				out, err := progCmd(filepath.Join(dir, "a")).Output()
				if err != nil {
					t.Errorf("<%s> %v: %v", h.name, mode, err)
					return nil
				}
				return strings.Split(strings.TrimSpace(string(out)), "\n")
			}
			want := says(gcc, append(append(slices.Clone(muslFlags), mode...), "-static", "-o", "a"))
			got := says(bin, append(slices.Clone(mode), "-c", "-o", "a.o"))
			if want == nil || got == nil {
				continue
			}
			if len(want) != len(got) {
				t.Errorf("<%s> %v: %d lines, musl's %d", h.name, mode, len(got), len(want))
				continue
			}
			for i := range want {
				name, _, _ := strings.Cut(want[i], " ")
				name = strings.TrimSuffix(name, ":")
				if v, ok := h.archive[name]; ok {
					want[i] = name + " " + v
				}
				if got[i] != want[i] {
					t.Errorf("<%s> %v: %s; musl: %s", h.name, mode, got[i], want[i])
				}
			}
		}
	}
}
