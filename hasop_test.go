package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// hasop_test.go — __has_builtin and the attribute operators against gcc 13.
//
// testdata/hasop/gcc_builtins.txt has the names for which gcc 13 on AArch64
// answers __has_builtin with 1 by default, and gcc_attributes.txt the
// attributes with the value of __has_attribute. Both were asked of gcc for
// every identifier in its compiler (the words of "strings cc1", and those
// with and without "__builtin_" and "__"); with GASTON_CHECK_GCC the tests ask
// gcc again for every name they use.

const hasopDir = "testdata/hasop/"

func hasopWords(t *testing.T, file string) [][]string {
	t.Helper()
	text, err := os.ReadFile(hasopDir + file)
	if err != nil {
		t.Fatal(err)
	}
	var lines [][]string
	for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
		lines = append(lines, strings.Fields(line))
	}
	return lines
}

// hasAnswers preprocesses one line for each query, text with operators in it,
// with the compiler cc and returns what each became.
func hasAnswers(t *testing.T, cc string, opts []string, queries []string) []string {
	t.Helper()
	var src strings.Builder
	for i, q := range queries {
		fmt.Fprintf(&src, "Q%d %s\n", i, q)
	}
	dir := tree(t, map[string]string{"q.c": src.String()})
	r := runIn(t, dir, cc, append(slices.Clone(opts), "-E", "q.c")...)
	if r.status != 0 {
		t.Fatalf("%s %v: exit %d\n%.2000s", filepath.Base(cc), opts, r.status, r.stderr)
	}
	answers := make([]string, len(queries))
	for _, line := range strings.Split(r.stdout, "\n") {
		tag, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		if i, err := strconv.Atoi(strings.TrimPrefix(tag, "Q")); err == nil && strings.HasPrefix(tag, "Q") && i < len(answers) {
			answers[i] = words(rest)
		}
	}
	return answers
}

// builtinsLacking says why gaston answers 0 for a name that gcc has built in:
// every such name matches one line, and every line a name.
var builtinsLacking = []struct{ names, why string }{
	{`f(16|32|64|128)x?b?$`, "the functions of the types _Float16 to _Float128x and of the bfloat16 type; gaston has the first and the last of them, with the constants only"},
	{`d(32|64|128)$`, "decimal floating point"},
	{`^__builtin_aarch64_`, "the machine's builtins: pointer authentication, CRC, the floating-point control registers, memory tags"},
	{`^__atomic_\w+_16$`, "an __atomic_ operation on 16 bytes calls libatomic in gcc; here every call of it is an error"},
	{`^__atomic_feraiseexcept$`, "gcc's helper for compound assignment to an atomic floating type"},
	{`^__builtin_(setjmp_setup|setjmp_receiver|nonlocal_goto|update_setjmp_buf)$`, "the pieces that gcc makes its own setjmp and longjmp from; the two are here"},
	{`^__builtin_(dwarf_cfa|dwarf_sp_column|init_dwarf_reg_size_table|eh_\w+|unwind_init|unwind_resume)$`, "unwinding and exceptions"},
	{`^__builtin_(apply|apply_args|return|va_arg_pack|va_arg_pack_len|next_arg|saveregs|aggregate_incoming_address)$`, "passing on the arguments of the function a call is in"},
	{`^__builtin_(alloca_with_align|alloca_with_align_and_max)$`, "what gcc makes variable length arrays from; alloca itself is here, and saving and restoring the stack pointer"},
	{`^__builtin_(init|adjust)_(trampoline|heap_trampoline|descriptor)$`, "nested functions"},
	{`^__builtin_speculation_safe_value(_\d+|_ptr)?$`, "speculation barriers"},
	{`^__builtin_(i|l|ll)(ceil|floor|rint|round)[fl]?$`, "rounding with conversion to an integer type in one step, where it is not a function of C (lrint, lround, llrint and llround are, and are here)"},
	{`^__builtin_(clz|ctz|clrsb|parity|popcount)imax$`, "the bit counts for intmax_t"},
	{`^__builtin_(powi|cexpi)[fl]?$`, "gcc's own functions for a power with an integer exponent and for e to the i times x"},
	{`^__builtin_(memcmp|strcmp|strncmp)_eq$`, "comparisons for equality only, which gcc makes from the others"},
	{`^__builtin_(thread_pointer|set_thread_pointer)$`, "the thread pointer"},
	{`^__builtin_(FILE|FUNCTION|LINE)$`, "the place of the caller of a function"},
	{`^__builtin_(assoc_barrier|bswap128|extend_pointer|has_attribute|issignaling|acc_on_device)$`, "not implemented"},
	{`^__cyg_profile_func_(enter|exit)$`, "the hooks of -finstrument-functions: gaston calls them, and a program that calls one declares it"},
}

// gastonBuiltinNames returns every name that the tables of gaston have as a
// built-in function, under any option.
func gastonBuiltinNames() []string {
	var names []string
	for name := range libraryBuiltins() {
		names = append(names, name, builtinPrefix+name)
	}
	for name := range ownBuiltins {
		names = append(names, builtinPrefix+name)
	}
	return append(names, slices.Collect(maps.Keys(atomicBuiltins))...)
}

func builtinQueries(names []string) []string {
	queries := make([]string, len(names))
	for i, n := range names {
		queries[i] = "__has_builtin(" + n + ")"
	}
	return queries
}

// TestHasBuiltin: __has_builtin answers 1 for nothing that gcc answers 0 for,
// and each name that gcc has and gaston answers 0 for has its reason in
// builtinsLacking. The options that take the plain names away take the same
// ones away as in gcc.
func TestHasBuiltin(t *testing.T) {
	bin := driverBin(t)
	inGcc := make(map[string]bool)
	for _, w := range hasopWords(t, "gcc_builtins.txt") {
		inGcc[w[0]] = true
	}
	// Names that neither has, and two that gaston has and gcc answers 0 for.
	names := []string{"nosuchfn", "__builtin_nosuchfn", "__builtin_va_arg", "__builtin_complex", "__builtin_va_list", "sizeof", "main"}
	names = append(names, slices.Collect(maps.Keys(inGcc))...)
	names = append(names, gastonBuiltinNames()...)
	slices.Sort(names)
	names = slices.Compact(names)
	queries := builtinQueries(names)

	lacking := make([]*regexp.Regexp, len(builtinsLacking))
	used := make([]int, len(builtinsLacking))
	for i, l := range builtinsLacking {
		lacking[i] = regexp.MustCompile(l.names)
	}
	claims, lacks := 0, 0
	byDefault := make(map[string]bool)
	for i, answer := range hasAnswers(t, bin, nil, queries) {
		name := names[i]
		if answer != "0" && answer != "1" {
			t.Errorf("__has_builtin(%s) is %q", name, answer)
		}
		if (answer == "1") != hasBuiltin(name) {
			t.Errorf("__has_builtin(%s) is %s, hasBuiltin says %v", name, answer, hasBuiltin(name))
		}
		switch {
		case answer == "1" && !inGcc[name]:
			t.Errorf("__has_builtin(%s) is 1, and 0 in gcc", name)
		case answer == "1":
			claims++
			byDefault[name] = true
		case inGcc[name]:
			lacks++
			why := 0
			for j, re := range lacking {
				if re.MatchString(name) {
					used[j]++
					why++
				}
			}
			if why != 1 {
				t.Errorf("__has_builtin(%s) is 0, and 1 in gcc: %d reasons in builtinsLacking", name, why)
			}
		}
	}
	for j, n := range used {
		if n == 0 {
			t.Errorf("builtinsLacking: nothing is lacking for %s", builtinsLacking[j].names)
		}
	}
	// 2,298 names in gcc. Here: 450 library functions by two names each, 89
	// that are gaston's own and 187 atomic operations.
	if len(inGcc) != 2298 || claims != 1181 || lacks != 1117 {
		t.Errorf("%d names in gcc 13, gaston has %d and lacks %d", len(inGcc), claims, lacks)
	}

	// What an option does to the answers, on a few names.
	for _, tt := range []struct{ opts, want string }{
		{"", "1 1 1 1 1 1 1"},
		{"-fno-builtin", "0 1 0 0 0 0 1"},
		{"-ffreestanding", "0 1 0 0 0 0 1"},
		{"-fno-builtin-strlen", "0 1 1 1 1 1 1"},
		{"-fno-builtin -fbuiltin", "1 1 1 1 1 1 1"},
		{"-std=c89", "1 1 0 0 0 0 1"},
		{"-std=c99", "1 1 1 0 0 0 1"},
		{"-std=gnu89", "1 1 1 1 1 1 1"},
	} {
		got := hasAnswers(t, bin, strings.Fields(tt.opts), []string{"__has_builtin(strlen) __has_builtin(__builtin_strlen) " +
			"__has_builtin(snprintf) __has_builtin(alloca) __has_builtin(stpcpy) __has_builtin(__memcpy_chk) __has_builtin(__atomic_load_n)"})
		if got[0] != tt.want {
			t.Errorf("%s: strlen, __builtin_strlen, snprintf, alloca, stpcpy, __memcpy_chk, __atomic_load_n\n\tgot  %s\n\twant %s", tt.opts, got[0], tt.want)
		}
	}
	if !checkGcc() {
		return
	}
	for _, opts := range []string{"", "-fno-builtin", "-ffreestanding", "-fno-builtin-strlen", "-fno-builtin -fbuiltin",
		"-std=c89", "-std=c99", "-std=c11", "-std=c17", "-std=c2x", "-std=gnu89", "-std=gnu99", "-std=gnu11", "-std=gnu2x"} {
		inGaston := hasAnswers(t, bin, strings.Fields(opts), queries)
		for i, answer := range hasAnswers(t, "gcc", strings.Fields(opts), queries) {
			name := names[i]
			switch {
			case opts == "" && (answer == "1") != inGcc[name]:
				t.Errorf("gcc: __has_builtin(%s) is %s: gcc_builtins.txt is not this gcc's", name, answer)
			case inGaston[i] != answer && (byDefault[name] || inGaston[i] != "0"):
				t.Errorf("%s: __has_builtin(%s) is %s, in gcc %s", opts, name, inGaston[i], answer)
			}
		}
	}
}

// ownBuiltinUses has a use of each of gaston's own built-in functions, by
// what follows "__builtin_": %s is the name, and the variables are those of
// builtinUse.
var ownBuiltinUses = []struct{ names, use string }{
	{`(add|sub|mul)_overflow`, "(void)%s(i, l, &ll);"},
	{`(add|sub|mul)_overflow_p`, "(void)%s(i, l, (short)0);"},
	{`s(add|sub|mul)_overflow`, "(void)%s(i, i, &i);"},
	{`s(add|sub|mul)l_overflow`, "(void)%s(l, l, &l);"},
	{`s(add|sub|mul)ll_overflow`, "(void)%s(ll, ll, &ll);"},
	{`u(add|sub|mul)_overflow`, "(void)%s(u, u, &u);"},
	{`u(add|sub|mul)l_overflow`, "(void)%s(ul, ul, &ul);"},
	{`u(add|sub|mul)ll_overflow`, "(void)%s(ull, ull, &ull);"},
	{`bswap(16|32)|clrsb|clz|ctz|parity|popcount`, "(void)%s(u);"},
	{`(clrsb|clz|ctz|parity|popcount)l`, "(void)%s(ul);"},
	{`bswap64|(clrsb|clz|ctz|parity|popcount)ll`, "(void)%s(ull);"},
	{`(huge_val|inf)f16`, "_Float16 h = %s(); (void)h;"},
	{`nans?f16b?`, "float h = %s(\"\"); (void)h;"},
	{`shuffle`, "typedef int v __attribute__((vector_size(16))); v a = {1}; (void)%s(a, a);"},
	{`shufflevector`, "typedef int v __attribute__((vector_size(16))); v a = {1}; (void)%s(a, a, 0, 1);"},
	{`convertvector`, "typedef int v __attribute__((vector_size(16))); typedef float w __attribute__((vector_size(16))); v a = {1}; (void)%s(a, w);"},
	{`assume_aligned`, "p = %s(p, 16);"},
	{`choose_expr`, "(void)%s(1, i, d);"},
	{`clear_padding`, "struct s v; %s(&v);"},
	{`extract_return_addr|frob_return_addr`, "p = %s(p);"},
	{`stack_save`, "p = %s();"},
	{`stack_restore`, "%s(p);"},
	{`classify_type|constant_p|isfinite|isnormal|isinf_sign`, "(void)%s(d);"},
	{`(dynamic_)?object_size`, "(void)%s(p, 0);"},
	{`expect`, "(void)%s(l, 1);"},
	{`expect_with_probability`, "(void)%s(l, 1, 0.5);"},
	{`fpclassify`, "(void)%s(0, 1, 2, 3, 4, d);"},
	{`frame_address|return_address`, "(void)%s(0);"},
	{`(huge_val|inf)[fl]?`, "(void)%s();"},
	{`isgreater|isgreaterequal|isless|islessequal|islessgreater|isunordered`, "(void)%s(d, 1.0f);"},
	{`nans[fl]?`, `(void)%s("");`},
	{`offsetof`, "(void)%s(struct s, m);"},
	{`prefetch`, "%s(p);"},
	{`setjmp`, "void *buf[5]; (void)%s(buf);"},
	{`longjmp`, "void *buf[5]; %s(buf, 1);"},
	{`trap|unreachable`, "%s();"},
	{`types_compatible_p`, "(void)%s(int, long);"},
	{`va_start`, "__builtin_va_list ap; %s(ap, last); __builtin_va_end(ap);"},
	{`va_end`, "__builtin_va_list ap; __builtin_va_start(ap, last); %s(ap);"},
	{`va_copy`, "__builtin_va_list ap, to; __builtin_va_start(ap, last); %s(to, ap); __builtin_va_end(to); __builtin_va_end(ap);"},
}

// builtinUse returns a function w<i> that uses the built-in function name
// with arguments of the right types, "" if the test has none for it.
func builtinUse(i int, name string) string {
	own, _ := strings.CutPrefix(name, builtinPrefix)
	if symbol, ok := librarySymbol(name); ok {
		// A function of the same type as the library function, which passes
		// its arguments on. (isnan and the like take any floating type.)
		fn := libraryBuiltins()[symbol].Fn
		if fn.NoProto {
			return fmt.Sprintf("int w%d(double a) { return %s(a); }", i, name)
		}
		if strings.HasPrefix(symbol, "nan") && len(symbol) <= 4 {
			// Known difference: the argument must be a string literal here;
			// gcc calls the function nan with any other.
			return fmt.Sprintf("%s w%d(void) { return %s(\"\"); }", gccTypeName(fn.Ret), i, name)
		}
		var params, args []string
		for j, p := range fn.Params {
			typ := gccTypeName(p)
			if typ == "__va_list" {
				typ = "__builtin_va_list"
			}
			if typ == "" {
				return ""
			}
			params, args = append(params, fmt.Sprintf("%s a%d", typ, j)), append(args, fmt.Sprintf("a%d", j))
		}
		if len(params) == 0 {
			params = []string{"void"}
		}
		call, result := fmt.Sprintf("%s(%s);", name, strings.Join(args, ", ")), gccTypeName(fn.Ret)
		if result != "void" {
			call = "return " + call
		}
		return fmt.Sprintf("%s w%d(%s) { %s }", result, i, strings.Join(params, ", "), call)
	}
	if b := atomicBuiltins[name]; b != nil {
		typ := map[int]string{0: "int", 1: "char", 2: "short", 4: "int", 8: "long", 16: "__int128"}[b.size]
		if b.flag {
			typ = "char"
		}
		var args []string
		for _, letter := range b.args {
			args = append(args, map[rune]string{'p': "&obj", 'v': "val", 'q': "&val", 'e': "&expected", 'r': "&result",
				'o': "5", 'z': "sizeof obj", 'a': "&obj"}[letter])
		}
		return fmt.Sprintf("void w%d(void) { %s obj = 0, val = 1, expected = 0, result; (void)%s(%s); (void)result; }",
			i, typ, name, strings.Join(args, ", "))
	}
	for _, u := range ownBuiltinUses {
		if regexp.MustCompile("^(" + u.names + ")$").MatchString(own) {
			return fmt.Sprintf("void w%d(int last, ...) { int i = 1; long l = 1; long long ll = 1; unsigned u = 1; unsigned long ul = 1; "+
				"unsigned long long ull = 1; double d = 1; void *p = &i; struct s { int m; }; (void)p; %s }", i, fmt.Sprintf(u.use, name))
		}
	}
	return ""
}

// TestHasBuiltinClaims: what __has_builtin answers 1 for is there. Every
// built-in function with such an answer is used once, with arguments of its
// types, and the uses compile. (The plain name of a library function is a
// call of that function, as it is in gcc; there is nothing to show for it.)
func TestHasBuiltinClaims(t *testing.T) {
	names := gastonBuiltinNames()
	slices.Sort(names)
	var src strings.Builder
	var used []string
	for _, name := range names {
		if !strings.HasPrefix(name, "__") || !hasBuiltin(name) || libraryBuiltins()[name] != nil {
			continue
		}
		use := builtinUse(len(used), name)
		if use == "" {
			t.Errorf("%s: no use of it in this test", name)
			continue
		}
		used = append(used, name)
		src.WriteString(use + "\n")
	}
	if len(used) != 731 {
		t.Errorf("%d built-in functions used", len(used))
	}
	dir := t.TempDir()
	srcFile := filepath.Join(dir, "uses.c")
	if err := os.WriteFile(srcFile, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr, err := quietly(t, func() error { return compileObjPath(srcFile, filepath.Join(dir, "uses.o"), nil) })
	line := regexp.MustCompile(`uses\.c:(\d+): (.*)`)
	if err != nil {
		stderr += err.Error()
	}
	for _, said := range strings.Split(stderr, "\n") {
		m := line.FindStringSubmatch(said)
		if m == nil || strings.HasPrefix(m[2], "warning: ") {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		t.Errorf("%s: %.150s\n\t%.200s", used[n-1], m[2], strings.Split(src.String(), "\n")[n-1])
	}
	if err != nil && !t.Failed() {
		t.Errorf("the uses do not compile: %v\n%.2000s", err, stderr)
	}
	if checkGcc() {
		// They are uses that gcc takes too.
		if r := runIn(t, dir, "gcc", "-w", "-fsyntax-only", "uses.c"); r.status != 0 {
			t.Errorf("gcc refuses the uses:\n%.3000s", r.stderr)
		}
	}

	// And the other way: a "__builtin_" name of gcc's with the answer 0 is one
	// that gaston does not know, whatever its arguments.
	var lacking []string
	src.Reset()
	for _, w := range hasopWords(t, "gcc_builtins.txt") {
		if name := w[0]; strings.HasPrefix(name, builtinPrefix) && !hasBuiltin(name) {
			lacking = append(lacking, name)
			fmt.Fprintf(&src, "void f%d(void) { %s(); }\n", len(lacking), name)
		}
	}
	if err := os.WriteFile(srcFile, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr, err = quietly(t, func() error { return compileObjPath(srcFile, filepath.Join(dir, "uses.o"), nil) })
	if err != nil {
		stderr += err.Error()
	}
	refused := make(map[string]bool)
	for _, m := range regexp.MustCompile(`uses\.c:\d+: unsupported builtin '(\w+)'`).FindAllStringSubmatch(stderr, -1) {
		refused[m[1]] = true
	}
	for _, name := range lacking {
		if !refused[name] {
			t.Errorf("__has_builtin(%s) is 0, and \"%s()\" is not refused as an unsupported builtin", name, name)
		}
	}
	if len(lacking) != 624 {
		t.Errorf("%d names with \"__builtin_\" that gcc has and gaston does not", len(lacking))
	}
}

// TestHasAttribute: the attribute operators answer as gcc 13 does, for every
// attribute that gcc has and every one in the tables of attrs.go, without a
// scope and with the scope "gnu", but for one kind: the attributes that are
// an error here answer 0.
func TestHasAttribute(t *testing.T) {
	bin := driverBin(t)
	inGcc := make(map[string]string)
	for _, w := range hasopWords(t, "gcc_attributes.txt") {
		inGcc[w[0]] = w[1]
	}
	// gcc has "volatile" as an old name of noreturn on a function. It is no
	// attribute here ("attribute directive ignored"), so the answer is 0.
	notHere := map[string]bool{"volatile": true}
	maps.Copy(notHere, unsupportedAttrs)

	names := []string{"mode", "nosuchattr", "gnu", "int", "__weak", "weak__"}
	for _, set := range []map[string]bool{unsupportedAttrs, ignoredAttrs} {
		names = append(names, slices.Collect(maps.Keys(set))...)
	}
	names = append(names, slices.Collect(maps.Keys(attrKinds))...)
	names = append(names, slices.Collect(maps.Keys(standardAttributes))...)
	names = append(names, slices.Collect(maps.Keys(inGcc))...)
	slices.Sort(names)
	names = slices.Compact(names)

	queries := make([]string, len(names))
	for i, n := range names {
		queries[i] = fmt.Sprintf("__has_attribute(%[1]s) __has_attribute(__%[1]s__) __has_c_attribute(%[1]s) __has_cpp_attribute(%[1]s) "+
			"__has_c_attribute(__%[1]s__) __has_attribute(gnu::%[1]s) __has_c_attribute(gnu::%[1]s) __has_cpp_attribute(__gnu__::__%[1]s__)", n)
	}
	// like gives the eight answers of gcc for the attribute name, and gaston's.
	like := func(name string, gcc bool) string {
		gnu, std, scoped := inGcc[name], strconv.Itoa(standardAttributes[name]), "0"
		if gnu == "" {
			gnu = std // _Noreturn, which the file does not have
		}
		if !gcc && notHere[name] {
			gnu = "0"
		}
		if gnu != "0" && name != "maybe_unused" && name != "nodiscard" && name != "_Noreturn" {
			scoped = "1" // an attribute of gcc's own, which those three of the standard are not
		}
		return strings.Join([]string{gnu, gnu, std, gnu, std, scoped, scoped, scoped}, " ")
	}
	for i, answer := range hasAnswers(t, bin, nil, queries) {
		name := names[i]
		if want := like(name, false); answer != want {
			t.Errorf("%s\n\tgot  %s\n\twant %s", queries[i], answer, want)
		}
		// Every attribute of gcc is in one table, or is one of the four that the comments above speak of.
		_, acts := attrKinds[name]
		tables := 0
		for _, in := range []bool{acts, name == "mode" || name == "vector_size", unsupportedAttrs[name], ignoredAttrs[name]} {
			if in {
				tables++
			}
		}
		if _, ok := inGcc[name]; ok && tables != 1 && name != "volatile" && name != "maybe_unused" && name != "nodiscard" {
			t.Errorf("the attribute %s of gcc is in %d tables of attrs.go", name, tables)
		}
		if _, ok := inGcc[name]; !ok && tables != 0 {
			t.Errorf("%s is in a table of attrs.go, and gcc 13 has no such attribute", name)
		}
	}
	if len(inGcc) != 107 || len(unsupportedAttrs) != 8 {
		t.Errorf("%d attributes in gcc 13, %d that are errors here", len(inGcc), len(unsupportedAttrs))
	}
	// A strict standard before C2X has no "::", and no attribute with a scope.
	scopes := []string{"__has_c_attribute(gnu::packed) __has_attribute(gnu::packed) __has_cpp_attribute(__gnu__::__packed__) " +
		"__has_c_attribute(gnu::deprecated) __has_c_attribute(nodiscard) __has_attribute(packed)"}
	for _, std := range []string{"c89", "c99", "c11", "c17", "c2x", "gnu89", "gnu99", "gnu11", "gnu17", "gnu2x"} {
		want := "1 1 1 1 202003 1"
		if strings.HasPrefix(std, "c") && std != "c2x" {
			want = "0 0 0 0 202003 1"
		}
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			if got := hasAnswers(t, cc, []string{"-std=" + std}, scopes)[0]; got != want {
				t.Errorf("%s -std=%s: %s\n\tgot  %s\n\twant %s", filepath.Base(cc), std, scopes[0], got, want)
			}
		}
	}
	if !checkGcc() {
		return
	}
	for i, answer := range hasAnswers(t, "gcc", nil, queries) {
		if want := like(names[i], true); answer != want {
			t.Errorf("gcc: %s\n\tgot  %s\n\twant %s", queries[i], answer, want)
		}
	}
}

// attributeUses has a declaration with each attribute that gaston acts on.
var attributeUses = map[string]string{
	"packed":                 "struct s { char c; int i; } __attribute__((packed)); enum __attribute__((packed)) e { A, B }; _Static_assert(sizeof(struct s) == 5 && sizeof(enum e) == 1, \"\");",
	"aligned":                "int v __attribute__((aligned(16)));",
	"weak":                   "int v __attribute__((weak));",
	"alias":                  "int target; extern int v __attribute__((alias(\"target\")));",
	"section":                "int v __attribute__((section(\"mine\")));",
	"copy":                   "int v __attribute__((section(\"mine\"))); int w __attribute__((copy(v)));",
	"transparent_union":      "union u { int *p; long *q; } __attribute__((transparent_union)); void f(union u); void g(long *q) { f(q); }",
	"visibility":             "int v __attribute__((visibility(\"hidden\")));",
	"constructor":            "void f(void) __attribute__((constructor));",
	"destructor":             "void f(void) __attribute__((destructor(200)));",
	"gnu_inline":             "extern inline __attribute__((gnu_inline)) int f(void) { return 1; }",
	"returns_twice":          "int f(void) __attribute__((returns_twice));",
	"no_instrument_function": "void f(void) __attribute__((no_instrument_function));",
	"cleanup":                "void done(int *p); void f(void) { int v __attribute__((cleanup(done))) = 0; }",
	"used":                   "static int v __attribute__((used));",
	"target":                 "__attribute__((target(\"+crc\"))) int f(void) { return 1; }",
	"always_inline":          "static inline __attribute__((always_inline)) int f(void) { return 1; }",
	"mode":                   "int v __attribute__((mode(DI)));",

	"assume":       "void f(int c) { __attribute__((assume(c > 0))); }",
	"deprecated":   "[[deprecated]] int f(void);",
	"fallthrough":  "int f(int a) { switch (a) { case 0: a++; __attribute__((fallthrough)); case 1: a++; [[fallthrough]]; case 2: a++; } return a; }",
	"maybe_unused": "void f(void) { [[maybe_unused]] int v; }",
	"nodiscard":    "[[nodiscard]] int f(void);",
	"noreturn":     "[[noreturn]] void f(void);",
	"_Noreturn":    "[[_Noreturn]] void f(void);",
}

// TestHasAttributeClaims: an attribute that an operator answers for is
// accepted: the ones that gaston acts on with their arguments, the ones of
// the standard in "[[ ]]", and every other as a bare name, which no table has
// if the compiler says "attribute directive ignored".
func TestHasAttributeClaims(t *testing.T) {
	names := slices.Collect(maps.Keys(attributeUses))
	names = append(names, slices.Collect(maps.Keys(ignoredAttrs))...)
	slices.Sort(names)
	names = slices.Compact(names)
	if len(names) != 17+1+77+3 { // acted on, "mode", dropped, and three of the standard only
		t.Errorf("%d attributes", len(names))
	}
	for _, name := range names {
		if hasAttribute("__has_attribute", "", name) == 0 {
			t.Errorf("__has_attribute(%s) is 0", name)
		}
		function := "void f(void)"
		if returnsAttrs[name] { // the most of them say something about a pointer that is returned
			function = "void *f(int)"
		}
		src := attributeUses[name]
		if src == "" {
			src = function + " __attribute__((" + withAttrArgs(name) + "));"
		}
		if err, warnings := compileWarnings(t, src+"\n"); err != "" || strings.Contains(warnings, "ignored") {
			t.Errorf("%s\n\terror %q, warnings %q", src, err, warnings)
		}
		// In brackets with the scope "gnu" it is the same attribute. (Each one
		// that gaston acts on, in each place: TestStdAttributes.)
		if hasAttribute("__has_c_attribute", "gnu", name) == 0 && standardAttributes[name] == 0 {
			t.Errorf("__has_c_attribute(gnu::%s) is 0", name)
		}
		if attributeUses[name] == "" && standardAttributes[name] == 0 {
			src = "[[gnu::" + withAttrArgs(name) + "]] " + function + ";"
			if err, warnings := compileWarnings(t, src+"\n"); err != "" || strings.Contains(warnings, "ignored") {
				t.Errorf("%s\n\terror %q, warnings %q", src, err, warnings)
			}
		}
	}
	for name := range unsupportedAttrs {
		src := "int v __attribute__((" + withAttrArgs(name) + "));"
		if err, _ := compileWarnings(t, src+"\n"); !strings.Contains(err, "is not supported") || hasAttribute("__has_attribute", "", name) != 0 {
			t.Errorf("%s\n\terror %q, and __has_attribute is %d", src, err, hasAttribute("__has_attribute", "", name))
		}
	}
}

// TestHasOperatorSyntax: where the operators are answered and what their
// operand may be. A row is a source text and what becomes of it: the text
// that is left, or after "error:" the errors, each with its line. With
// GASTON_CHECK_GCC gcc is asked for both; inGcc is its text where that is
// another, with the reason in the comment.
func TestHasOperatorSyntax(t *testing.T) {
	bin := driverBin(t)
	for _, tt := range []struct{ src, want, inGcc string }{
		// In the text of the program and in #if, #elif.
		{"int a = __has_builtin(strlen) + __has_builtin(nosuch);", "int a = 1 + 0;", ""},
		{"#if __has_builtin(strlen) && !__has_builtin(nosuch)\nyes\n#endif", "yes", ""},
		{"#if 0\n#elif __has_attribute(packed) > 0 && __has_c_attribute(nodiscard) > 202000\nyes\n#endif", "yes", ""},
		{"__has_builtin\n(\nstrlen\n) __has_attribute ( /* one */ packed )", "1 1", ""},
		// The operand is macro-expanded, and so is the text with the operator in it.
		{"#define N strlen\n__has_builtin(N) __has_attribute(N)", "1 0", ""},
		{"#define E\n__has_builtin(E strlen E)", "1", ""},
		{"#define P (strlen)\n__has_builtin P", "1", ""},
		{"#define ID(x) x\n__has_builtin(ID(strlen)) __has_attribute(ID(packed)) ID(__has_builtin(strlen))", "1 1 1", ""},
		{"#define Q __has_builtin(strlen)\n#if Q\nyes Q\n#endif", "yes 1", ""},
		{"#define C(a,b) a##b\nC(__has_,builtin)(strlen)", "1", ""},
		{"#define S(x) #x\n#define X(x) S(x)\nX(__has_builtin(strlen)) S(__has_builtin(strlen))", `"1" "__has_builtin(strlen)"`, ""},
		{"#define F(x) x\nF(__has_builtin)(strlen)", "error:2: missing '(' after \"__has_builtin\"", ""},
		// They are defined, can be given another meaning and can be taken away.
		{"#ifdef __has_builtin\nyes\n#endif\n#if defined(__has_builtin) && defined __has_attribute && defined(__has_c_attribute) && defined(__has_cpp_attribute)\nall\n#endif", "yes all", ""},
		{"#ifndef __has_c_attribute\nno\n#else\nyes\n#endif", "yes", ""},
		{"#define __has_builtin(x) 7\n__has_builtin(strlen)\n#undef __has_builtin\n__has_builtin(strlen)", "7 __has_builtin(strlen)", ""},
		{"#define __has_attribute 3\n__has_attribute", "3", ""},
		{"#undef __has_builtin\n#ifdef __has_builtin\nyes\n#else\nno\n#endif\n#if defined __has_builtin\nyes\n#endif\n__has_builtin(strlen) __has_attribute(packed)", "no __has_builtin(strlen) 1", ""},
		{"#undef __has_builtin\n#if __has_builtin(strlen)\n#endif", "error:2: missing binary operator before token \"(\"", ""},
		// Attributes: a name with underscores, and a scope.
		{"__has_attribute(__packed__) __has_c_attribute(__nodiscard__) __has_cpp_attribute(__nodiscard__)", "1 202003 202003", ""},
		{"__has_c_attribute(clang::packed) __has_attribute(nosuch::packed) __has_cpp_attribute(gnu::nosuch)", "0 0 0", ""},
		// "[[gnu::packed]]" packs (stdattr.go): with the scope "gnu" the answer is that of the name alone, 1 or 0.
		{"__has_attribute(gnu::packed) __has_c_attribute(__gnu__::__packed__) __has_cpp_attribute(gnu:: packed) __has_c_attribute(gnu ::\npacked)", "1 1 1 1", ""},
		{"__has_c_attribute(gnu::deprecated) __has_c_attribute(gnu::noreturn) __has_c_attribute(gnu::mode) __has_c_attribute(gnu::maybe_unused) __has_c_attribute(gnu::_Noreturn)", "1 1 1 0 0", ""},
		// The operand: one identifier, for an attribute after a scope too.
		{"__has_builtin strlen", "error:1: missing '(' after \"__has_builtin\"", ""},
		{"__has_builtin()", "error:1: macro \"__has_builtin\" requires an identifier", ""},
		{"__has_builtin(1)", "error:1: macro \"__has_builtin\" requires an identifier", ""},
		{"__has_builtin((strlen))", "error:1: macro \"__has_builtin\" requires an identifier", ""},
		{"__has_builtin(strlen strlen)", "error:1: expected ')' after \"strlen\"", ""},
		{"x\n__has_builtin(strlen", "error:2: expected ')' after \"strlen\"", ""},
		{"__has_builtin(__has_attribute(packed))", "error:1: macro \"__has_builtin\" requires an identifier", ""},
		{"__has_builtin(__has_builtin)", "error:1: missing '(' after \"__has_builtin\";1: macro \"__has_builtin\" requires an identifier", ""},
		{"__has_attribute", "error:1: missing '(' after \"__has_attribute\"", ""},
		{"__has_attribute()", "error:1: macro \"__has_attribute\" requires an identifier", ""},
		{"__has_attribute(\"packed\")", "error:1: macro \"__has_attribute\" requires an identifier", ""},
		{"__has_attribute((packed))", "error:1: macro \"__has_attribute\" requires an identifier", ""},
		{"__has_attribute(gnu::)", "error:1: attribute identifier required after scope", ""},
		{"__has_attribute(gnu::1)", "error:1: attribute identifier required after scope", ""},
		{"__has_attribute(packed packed)", "error:1: missing ')' after \"__has_attribute\"", ""},
		{"__has_attribute(packed", "error:1: missing ')' after \"__has_attribute\"", ""},
		{"__has_attribute(gnu::packed::x)", "error:1: missing ')' after \"__has_attribute\"", ""},
		{"__has_attribute(gnu : : packed)", "error:1: missing ')' after \"__has_attribute\"", ""},
		{"__has_attribute(gnu:/**/:packed)", "error:1: missing ')' after \"__has_attribute\"", ""},
		{"#if __has_builtin\n#endif", "error:1: missing '(' after \"__has_builtin\"", ""},
		{"#if __has_builtin()\n#endif", "error:1: macro \"__has_builtin\" requires an identifier", ""},
		{"#if __has_builtin(strlen strlen)\n#endif", "error:1: expected ')' after \"strlen\"", ""},
		{"#if __has_builtin(strlen\n#endif", "error:1: expected ')' after \"strlen\"", ""},
		{"#if 0 && __has_builtin()\n#endif", "error:1: macro \"__has_builtin\" requires an identifier", ""},
		{"#if __has_attribute(gnu::)\n#endif", "error:1: attribute identifier required after scope", ""},
		{"#if __has_attribute(packed packed)\n#endif", "error:1: missing ')' after \"__has_attribute\"", ""},
		// gcc's name for the three attribute operators in this message is the first's.
		{"#if __has_c_attribute(1)\n#endif", "error:1: macro \"__has_c_attribute\" requires an identifier", "error:1: macro \"__has_attribute\" requires an identifier"},
		// The operators of #include are for #if alone; in gcc they are an error elsewhere.
		{"__has_include(<stddef.h>)", "__has_include(<stddef.h>)", "error:1: \"__has_include\" used outside of preprocessing directive"},
	} {
		dir := tree(t, map[string]string{"q.c": tt.src + "\n"})
		became := func(cc string, opts ...string) string {
			r := runIn(t, dir, cc, append(opts, "-E", "q.c")...)
			var errs, text []string
			for _, line := range strings.Split(r.stderr, "\n") {
				// "q.c:1: #if: message" here, "q.c:1:5: error: message" in gcc.
				if m := regexp.MustCompile(`^q\.c:(\d+):(?:\d+: error:| #if:)? (.*)$`).FindStringSubmatch(line); m != nil && !strings.Contains(m[2], "warning: ") {
					errs = append(errs, m[1]+": "+m[2])
				}
			}
			for _, line := range strings.Split(r.stdout, "\n") {
				if !strings.HasPrefix(line, "#") {
					text = append(text, line)
				}
			}
			switch {
			case (r.status != 0) != (len(errs) > 0):
				t.Errorf("%s: %q\n\texit %d with\n%s", cc, tt.src, r.status, r.stderr)
			case len(errs) > 0:
				return "error:" + strings.Join(errs, ";")
			}
			return words(strings.Join(text, " "))
		}
		if got := became(bin); got != tt.want {
			t.Errorf("%q\n\tgot  %s\n\twant %s", tt.src, got, tt.want)
		}
		if !checkGcc() {
			continue
		}
		want := tt.inGcc
		if want == "" {
			want = tt.want
		}
		// gcc goes on after an error and can have a second about what is left.
		if got := became("gcc", "-P"); got != want && !strings.HasPrefix(got, want+";") {
			t.Errorf("gcc: %q\n\tgot  %s\n\twant %s", tt.src, got, want)
		}
	}
}
