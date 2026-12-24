package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// sbase is suckless's Unix utilities, one binary each: all but getconf, whose
// header is written by a script. The steps are a session with them: text
// tools on files made by sbaseSetup, checksums, and work on a directory tree.
// Nothing here prints a time, a user, a path of the machine or the order of a
// directory.
func sbase() program {
	p := program{
		name: "sbase", dir: "sbase-0.1",
		cflags: []string{"-D_DEFAULT_SOURCE", "-D_NETBSD_SOURCE", "-D_BSD_SOURCE", "-D_XOPEN_SOURCE=700", "-D_FILE_OFFSET_BITS=64"},
		setup:  sbaseSetup,
	}
	for _, u := range strings.Fields("basename cal cat chgrp chmod chown chroot cksum cmp cols comm cp cron cut date dd " +
		"dirname du echo ed env expand expr false find flock fold grep head hostname join kill link ln logger logname " +
		"ls md5sum mkdir mkfifo mknod mktemp mv nice nl nohup od paste pathchk printenv printf pwd readlink renice rev " +
		"rm rmdir sed seq setsid sha1sum sha224sum sha256sum sha384sum sha512-224sum sha512-256sum sha512sum sleep " +
		"sort split sponge strings sync tail tar tee test tftp time touch tr true tsort tty uname unexpand uniq unlink " +
		"uudecode uuencode wc which whoami xargs xinstall yes") {
		p.bins = append(p.bins, binary{u, []string{u + ".c", "libutil/*.c", "libutf/*.c"}})
	}
	p.steps = []step{
		// Text.
		run("cat", "README", "LICENSE").to("cat.out"),
		run("wc", "README", "LICENSE", "rec.txt", "cat.out"),
		run("wc", "-m", "LICENSE"),
		run("head", "-n", "7", "rec.txt"),
		run("tail", "-n", "7", "rec.txt"),
		run("tail", "-c", "120", "LICENSE"),
		run("cut", "-d", ":", "-f", "1,3", "rec.txt"),
		run("cut", "-c", "1-10,15-", "rec.txt"),
		run("sort", "-t", ":", "-k", "3n", "-k", "2", "rec.txt"),
		run("sort", "-r", "-u", "words.txt"),
		run("sort", "-n", "-r", "nums.txt"),
		run("sort", "-c", "a.txt"),
		run("sort", "-c", "names.txt").failing(),
		run("uniq", "-c", "dup.txt"),
		run("uniq", "-d", "dup.txt"),
		run("uniq", "-c", "-f", "1", "dup.txt"),
		run("comm", "a.txt", "b.txt"),
		run("comm", "-12", "a.txt", "b.txt"),
		run("join", "a.kv", "b.kv"),
		run("join", "-a", "1", "-e", "none", "-o", "0,1.2,2.2", "a.kv", "b.kv"),
		run("paste", "-d", ":,", "a.txt", "b.txt", "names.txt"),
		run("paste", "-s", "-d", "+", "nums.txt"),
		run("grep", "-n", "-i", "the", "README", "LICENSE"),
		run("grep", "-c", "-E", "^(To|You) |sbase-box$", "README"),
		run("grep", "-v", "-F", "-x", "-f", "a.txt", "b.txt"),
		run("grep", "-l", "-E", "sed|ed", "README", "TODO", "LICENSE"),
		run("grep", "-q", "no such thing", "README").failing(),
		run("sed", "-n", "/^[0-9]*:a/p", "rec.txt"),
		run("sed", "-E", `s/([0-9]+):([a-z]+)/\2=\1/;y/abc/ABC/;5,10d`, "rec.txt"),
		run("sed", "-f", "sed.cmd", "LICENSE"),
		run("sed", "-n", "$=", "rec.txt"),
		run("sed", "1!G;h;$!d", "names.txt"),
		run("tr", "a-z", "A-Z").from("LICENSE"),
		run("tr", "-d", "aeiou").from("names.txt"),
		run("tr", "-cd", `[:digit:]\n`).from("rec.txt"),
		run("tr", "-s", " ", `\n`).from("LICENSE"),
		run("fold", "-s", "-w", "40", "LICENSE"),
		run("expand", "-t", "4", "tabs.txt").to("expanded.txt"),
		run("unexpand", "-a", "-t", "4", "expanded.txt"),
		run("nl", "-b", "a", "-w", "3", "-s", ": ", "TODO"),
		run("rev", "names.txt"),
		run("cols", "-c", "72", "words.txt"),
		run("tsort", "deps.txt"),
		run("ed", "-s", "ed.txt").from("ed.cmd"),
		run("cat", "ed.txt"),
		run("strings", "-n", "6", "bin.dat"),
		run("xargs", "-n", "4", "./echo").from("names.txt"),
		run("xargs", "-s", "60", "./echo", "pre").from("names.txt"),
		run("sponge", "sponge.out").from("names.txt"),
		run("tee", "tee1", "tee2").from("names.txt"),
		run("cmp", "tee1", "sponge.out"),
		// Numbers, dates, words.
		run("seq", "-s", ",", "1", "3", "40"),
		run("seq", "-w", "8", "12"),
		run("seq", "-f", "%06.2f", "1", ".25", "2"),
		run("expr", "7", "*", "6"),
		run("expr", "(", "3", "+", "4", ")", "*", "5", "%", "8"),
		run("expr", "abcdef", ":", `ab\(.*\)f`),
		run("expr", "1", "=", "2").failing(),
		run("test", "5", "-gt", "3"),
		run("test", "-n", "").failing(),
		run("test", "!", "-e", "nosuch"),
		run("printf", `%5d|%-6s|%x|%o|%c|%5.2f|%e\n`, "42", "ab", "255", "8", "z", "3.14159", "1e10"),
		run("printf", `%s\t%b\n`, `a\tb`, `c\td`),
		run("echo", "-n", "no", "newline"),
		run("basename", "/usr/lib/libc.a", ".a"),
		run("dirname", "/usr/lib/libc.a"),
		run("cal", "9", "1752"),
		run("cal", "-3", "-m", "2", "2024"),
		run("cal", "-y", "2000"),
		run("date", "-u", "-d", "1700000000", "+%Y-%m-%d %H:%M:%S %a %b %j %U %Z"),
		run("kill", "-l"),
		run("env", "-i", "A=1", "B=two words", "./printenv"),
		run("nice", "-n", "5", "./echo", "nice"),
		run("nohup", "./echo", "nohup"),
		run("flock", "lock", "./echo", "locked"),
		run("pathchk", "-p", "some/path/name"),
		run("true"),
		run("false").failing(),
		// Bytes and sums.
		run("cksum", "README", "Makefile", "bin.dat"),
		run("cmp", "README", "LICENSE").failing(),
		run("cmp", "-l", "a.txt", "b.txt").failing(),
		run("dd", "if=bin.dat", "of=dd.out", "bs=512", "skip=3", "count=20"),
		run("od", "-A", "x", "-t", "x1", "dd.out"),
		run("od", "-A", "d", "-t", "u2", "-j", "8192", "dd.out"),
		run("od", "-t", "c", "names.txt"),
		run("md5sum", "README", "bin.dat").to("md5.sums"),
		run("md5sum", "-c", "md5.sums"),
		run("cat", "md5.sums"),
		run("sha1sum", "README", "bin.dat"),
		run("sha224sum", "README", "bin.dat"),
		run("sha256sum", "README", "bin.dat"),
		run("sha384sum", "README", "bin.dat"),
		run("sha512sum", "README", "bin.dat"),
		run("sha512-224sum", "README", "bin.dat"),
		run("sha512-256sum", "README", "bin.dat"),
		run("uuencode", "-m", "bin.dat", "bin.dat").to("bin.uu"),
		run("uudecode", "-o", "bin.back", "bin.uu"),
		run("cmp", "bin.dat", "bin.back"),
		run("uuencode", "dd.out", "dd.out").to("dd.uu"),
		run("cksum", "bin.uu", "dd.uu"),
		run("split", "-l", "100", "rec.txt", "part-"),
		run("wc", "-l", "part-aa", "part-ab", "part-ac", "part-ad"),
		run("cat", "part-aa", "part-ab", "part-ac", "part-ad").to("joined.txt"),
		run("cmp", "joined.txt", "rec.txt"),
		// Files and directories.
		run("ls", "-1", "tree"),
		run("ls", "-R", "-p", "tree"),
		run("find", "tree", "-type", "f", "-name", "*.txt").to("found.txt"),
		run("sort", "found.txt"),
		run("find", "tree", "-name", "file.txt", "-exec", "./cat", "{}", ";"),
		run("cp", "-R", "tree", "tree2"),
		run("ls", "-R", "tree2"),
		run("tar", "-c", "-f", "t.tar", "tree2"),
		run("rm", "-r", "tree2"),
		run("test", "-e", "tree2").failing(),
		run("tar", "-t", "-f", "t.tar").to("tar.list"),
		run("sort", "tar.list"),
		run("tar", "-x", "-f", "t.tar"),
		run("cat", "tree2/a/b/c/file.txt"),
		run("mkdir", "-p", "-m", "750", "d1/d2/d3"),
		run("touch", "-t", "202401020304.05", "d1/d2/d3/f"),
		run("mv", "d1/d2/d3/f", "d1/g"),
		run("rmdir", "d1/d2/d3", "d1/d2"),
		run("test", "-d", "d1/d2").failing(),
		run("test", "-f", "d1/g"),
		run("chmod", "u=rw,g=r,o=", "d1/g"),
		run("test", "-x", "d1/g").failing(),
		run("chmod", "-R", "a+x", "d1"),
		run("test", "-x", "d1/g"),
		run("ln", "-s", "README", "soft"),
		run("readlink", "soft"),
		run("ln", "README", "hard"),
		run("link", "README", "hard2"),
		run("cmp", "hard", "hard2"),
		run("unlink", "hard2"),
		run("mkfifo", "fifo"),
		run("test", "-p", "fifo"),
		run("xinstall", "-d", "inst"),
		run("xinstall", "-m", "600", "README", "inst"),
		run("cmp", "inst/README", "README"),
	}
	p.outputs = []string{"cat.out", "expanded.txt", "sponge.out", "tee2", "dd.out", "bin.uu", "bin.back", "dd.uu", "joined.txt"}
	return p
}

// sbaseSetup writes the inputs of sbase's steps: the same files every time.
func sbaseSetup(src, _, work string) error {
	for _, f := range []string{"README", "LICENSE", "Makefile", "TODO"} {
		if err := copyFiles(filepath.Join(src, f), work); err != nil {
			return err
		}
	}
	r := rand.New(rand.NewPCG(7, 2))
	words := strings.Fields("amber birch cedar dune ember fjord grove heath inlet jetty knoll larch marsh notch oxbow " +
		"plain quay ridge shoal tarn upland vale weir yard zenith")
	pick := func() string { return words[r.IntN(len(words))] }
	lines := func(n int, line func(i int) string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(line(i))
			b.WriteByte('\n')
		}
		return b.String()
	}
	subset := func(keep func(i int) bool) []string {
		var out []string
		for i, w := range words {
			if keep(i) {
				out = append(out, w)
			}
		}
		return out
	}
	a, b := subset(func(i int) bool { return i%3 != 0 }), subset(func(i int) bool { return i%4 != 1 })
	kv := func(keys []string, tag string) string {
		return lines(len(keys), func(i int) string { return fmt.Sprintf("%s %s%d", keys[i], tag, i) })
	}
	shuffled := slices.Clone(words)
	r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	files := map[string]string{
		"rec.txt":             lines(400, func(i int) string { return fmt.Sprintf("%03d:%s:%d:%s", i, pick(), r.IntN(100000), pick()) }),
		"words.txt":           lines(120, func(int) string { return pick() }),
		"nums.txt":            lines(60, func(int) string { return fmt.Sprint(r.IntN(2000) - 1000) }),
		"names.txt":           strings.Join(shuffled, "\n") + "\n",
		"a.txt":               strings.Join(a, "\n") + "\n",
		"b.txt":               strings.Join(b, "\n") + "\n",
		"a.kv":                kv(a, "left"),
		"b.kv":                kv(b, "right"),
		"dup.txt":             lines(80, func(i int) string { return fmt.Sprintf("%d %s", i/7, words[(i/3)%5]) }),
		"deps.txt":            lines(len(words)-1, func(i int) string { return words[(i*7)%len(words)/2] + " " + words[len(words)/2+i/2] }),
		"tabs.txt":            lines(30, func(i int) string { return strings.Repeat("\t", i%4) + pick() + "\t" + pick() + "  \t" + pick() }),
		"ed.txt":              lines(20, func(i int) string { return fmt.Sprintf("line %d: %s", i+1, pick()) }),
		"ed.cmd":              "3,5d\n1a\ninserted after the first\n.\n/line 1[0-9]/s/line/LINE/\ng/e/s/e/E/\n$t0\n,n\nw\nq\n",
		"sed.cmd":             "/^$/d\n1,3{\ns/^/> /\n}\n/Permission/,/Software/{\ny/aeiou/AEIOU/\n}\n$a\\\nthe end\n",
		"tree/a/b/c/file.txt": "the deepest file\n",
		"tree/a/x.txt":        "x\n",
		"tree/a/b/notes":      "not a txt\n",
		"tree/z.txt":          "z\n",
	}
	for name, text := range files {
		path := filepath.Join(work, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return sample(filepath.Join(work, "bin.dat"), 11, 64<<10)
}
