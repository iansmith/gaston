package main

import (
	"path/filepath"
)

// The third set of programs: more codecs, parsers, utilities and arithmetic,
// to find what ordinary C still meets.

func lz4() program {
	lib := []string{"lib/*.c"}
	p := program{
		name: "lz4", dir: "lz4-1.10.0", incs: []string{"lib", "programs"},
		cflags: []string{"-DXXH_NAMESPACE=LZ4_", "-DLZ4IO_MULTITHREAD"},
		bins: []binary{
			{"lz4", append([]string{"programs/*.c"}, lib...)},
			{"frametest", append([]string{"tests/frametest.c"}, lib...)},
			{"fuzzer", append([]string{"tests/fuzzer.c"}, lib...)},
		},
		setup: func(_, _, work string) error { return sample(filepath.Join(work, "in"), 11, 4<<20) },
	}
	for _, opts := range [][]string{{"-1"}, {"-9"}, {"-12", "-BD", "-B4"}, {"--fast=3", "--no-frame-crc"},
		{"-3", "-T4", "--content-size"}, {"-l", "-9"}} {
		name := "c" + opts[0] + ".lz4"
		args := append([]string{"-q", "-f"}, opts...)
		p.steps = append(p.steps,
			run("lz4", append(args, "in", name)...),
			run("lz4", "-q", "-f", "-d", name, "back"+opts[0]))
		p.outputs = append(p.outputs, name, "back"+opts[0])
	}
	p.steps = append(p.steps,
		run("lz4", "-t", "-m", "c-1.lz4", "c-9.lz4", "c-12.lz4"),
		run("lz4", "--list", "-m", "c-3.lz4", "c-9.lz4"),
		run("lz4", "-d", "-c", "no-such-file.lz4").failing(),
		run("lz4", "-d", "in", "out").failing(),
		run("frametest", "-s7", "-i300", "-q"),
		run("fuzzer", "--no-prompt", "-vvv", "-s7", "-i60"))
	return p
}

func brotli() program {
	p := program{
		name: "brotli", dir: "brotli-1.1.0", incs: []string{"c/include"},
		bins: []binary{{"brotli", []string{"c/common/*.c", "c/dec/*.c", "c/enc/*.c", "c/tools/brotli.c"}}},
		setup: func(_, _, work string) error {
			if err := sample(filepath.Join(work, "small"), 13, 9<<10+5); err != nil {
				return err
			}
			return sample(filepath.Join(work, "in"), 12, 1<<20)
		},
	}
	for _, opts := range [][]string{{"-q", "0"}, {"-q", "2", "-w", "16"}, {"-q", "5"}, {"-q", "9", "-w", "24"},
		{"-q", "11", "--large_window=26"}} {
		name := "q" + opts[1] + ".br"
		p.steps = append(p.steps,
			run("brotli", append([]string{"-f", "-o", name}, append(opts, "in")...)...),
			run("brotli", "-f", "-d", "-o", "back"+opts[1], name))
		p.outputs = append(p.outputs, name, "back"+opts[1])
	}
	p.steps = append(p.steps,
		run("brotli", "-t", "q0.br", "q5.br", "q9.br"),
		run("brotli", "-c", "-q", "10").from("small").to("small.br"),
		run("brotli", "-d", "-c").from("small.br").to("small.back"),
		run("brotli", "-d", "-c", "in").failing(),
		run("brotli", "-t", "no-such-file.br").failing())
	p.outputs = append(p.outputs, "small.br", "small.back")
	return p
}

func miniz() program {
	lib := prefixed(".", "miniz miniz_tdef miniz_tinfl miniz_zip")
	bin := func(name string) binary { return binary{name, append([]string{"examples/" + name + ".c"}, lib...)} }
	p := program{
		name: "miniz", dir: "miniz-3.0.2", incs: []string{"gen", "."},
		gen:   map[string]string{"miniz_export.h": "ours/miniz_export.h"},
		bins:  []binary{bin("example1"), bin("example2"), bin("example3"), bin("example4"), bin("example5"), bin("example6")},
		setup: func(_, _, work string) error { return sample(filepath.Join(work, "in"), 14, 3<<20+11) },
	}
	p.steps = []step{
		run("example1"),
		run("example2"),
		run("example3", "-l9", "c", "in", "z9"),
		run("example3", "d", "z9", "back9"),
		run("example3", "-l1", "c", "in", "z1"),
		run("example4", "z1", "back1"),
		run("example5", "-l10", "c", "in", "t10"),
		run("example5", "d", "t10", "back10"),
		run("example5", "-l3", "c", "in", "t3"),
		run("example5", "d", "t3", "back3"),
		run("example6"),
		run("example3", "d", "in", "bad").failing(),
	}
	// The archive that example2 writes has the time in it.
	p.outputs = []string{"z9", "back9", "z1", "back1", "t10", "back10", "t3", "back3", "mandelbrot.png"}
	return p
}

func programs3() []program {
	return []program{lz4(), brotli(), brotli().with("brotli-no-rbit", "-DBROTLI_BUILD_NO_RBIT"), miniz()}
}
