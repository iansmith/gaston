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

func programs3() []program {
	return []program{lz4()}
}
