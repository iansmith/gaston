package main

import (
	"fmt"
	"path/filepath"
)

// stb is a driver of ours over nine of the single-header libraries. The
// images are libpng's test suite and the JPEG package's samples.
func stb() program {
	images := []string{"basn0g01.png", "basn0g16.png", "basn2c08.png", "basn2c16.png", "basn3p04.png", "basn4a08.png",
		"basn6a16.png", "ibasn3p08.png", "ibasn6a16.png", "ftbbn3p08.png", "ftbwn0g16.png", "testorig.jpg", "testprog.jpg", "testimgp.jpg", "testimg.bmp",
		"testimg.gif", "testimg.ppm"}
	p := program{
		name: "stb", dir: "stb-21866938dc8288aec83f31bb02e655a0d3847cd7", incs: []string{"."},
		bins: []binary{{"stb-run", []string{"ours/stb-run.c"}}},
		setup: func(src, workloads, work string) error {
			if err := copyFiles(filepath.Join(src, "..", "libpng-1.6.43", "contrib", "pngsuite", "*.png"), work); err != nil {
				return err
			}
			if err := copyFiles(filepath.Join(src, "..", "jpeg-9f", "testi*"), work); err != nil {
				return err
			}
			if err := copyFiles(filepath.Join(src, "..", "jpeg-9f", "test*.jpg"), work); err != nil {
				return err
			}
			return copyFiles(filepath.Join(workloads, "stb-run.c"), work)
		},
	}
	// The first argument is what the lexer reads; stb_image refuses it.
	p.steps = []step{run("stb-run", append([]string{"stb-run.c"}, images...)...)}
	for i := range 6 {
		for _, ext := range []string{"png", "bmp", "tga", "jpg", "hdr"} {
			p.outputs = append(p.outputs, fmt.Sprintf("out%d.%s", i, ext))
		}
	}
	return p
}
