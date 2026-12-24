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

func programs3() []program {
	return []program{lz4(), brotli(), brotli().with("brotli-no-rbit", "-DBROTLI_BUILD_NO_RBIT")}
}
