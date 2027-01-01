package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// muslBucketReport summarizes a baseline compile sweep over a set of C files:
// every file is compiled in-process and failures are grouped into buckets
// by normalized error class. The bucket dashboard is the progress metric for
// the musl effort (design/musl-support-plan.md M1).
type muslBucketReport struct {
	Total  int
	Passed int
	Bucket map[string][]string // error class → files
}

var (
	bucketQuoted  = regexp.MustCompile(`(['"])[^'"]*(['"])`)
	bucketNumbers = regexp.MustCompile(`\b\d+\b`)
	bucketPathPfx = regexp.MustCompile(`(^|\s)\S+\.(c|h):(\d+:)*\s*`)
	bucketAfter   = regexp.MustCompile(`after: "([^"]*)"`)
	bucketToken   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*|^[0-9]+|^[^\sA-Za-z0-9_]{1,2}`)
)

// bucketClass normalizes an error message into a bucket key: quoted tokens,
// numbers, and file:line prefixes are collapsed so that instances of the
// same defect land in one bucket.
func bucketClass(stage, msg string) string {
	// goyacc reports every parse failure as the same "syntax error" string;
	// the discriminating signal is the source context — key parse buckets on
	// the token at the error point instead.
	if stage == "parse" && strings.HasPrefix(msg, "syntax error") {
		if m := bucketAfter.FindStringSubmatch(msg); m != nil {
			at := strings.TrimSpace(m[1])
			if tok := bucketToken.FindString(at); tok != "" {
				return "parse: syntax error at '" + tok + "'"
			}
		}
		return "parse: syntax error"
	}
	msg = strings.SplitN(msg, "\n", 2)[0]
	msg = bucketPathPfx.ReplaceAllString(msg, " ")
	msg = bucketQuoted.ReplaceAllString(msg, "'…'")
	msg = bucketNumbers.ReplaceAllString(msg, "N")
	msg = strings.TrimSpace(msg)
	if len(msg) > 90 {
		msg = msg[:90] + "…"
	}
	return stage + ": " + msg
}

// compileOneForBucket runs the full in-process pipeline (preprocess, parse,
// semcheck, IR, objgen) on one file, returning "" on success or the bucket
// class of the first failure. Panics anywhere in the pipeline are recovered
// and bucketed.
func compileOneForBucket(srcPath string, includes []string, defines []string) string {
	return compileUnit(muslUnit{srcPath, defines}, sweepOptions{includes: includes}, "")
}

// muslUnit is one translation unit of a sweep.
type muslUnit struct {
	src     string
	defines []string
}

// sweepOptions are the command-line settings common to all units of a sweep.
type sweepOptions struct {
	includes []string
	noStdInc bool // -nostdinc
}

// assembling is held while the preprocessor's settings are the assembler's.
var assembling sync.Mutex

// assembleUnit is compileUnit for a .S file.
func assembleUnit(pp *preprocessor, srcPath, raw, outPath string) string {
	assembling.Lock()
	restore := pp.forAssembler()
	text, err := pp.Preprocess(raw, srcPath)
	restore()
	assembling.Unlock()
	if err != nil {
		return bucketClass("preprocess", err.Error())
	}
	src, bad := newAsmSource(srcPath, text, targetSystem.format)
	if bad != nil {
		return bucketClass("assemble", bad.msg)
	}
	obj, messages := assembleObject(src, false)
	if obj == nil {
		return bucketClass("assemble", messages)
	}
	if outPath != "" {
		if err := os.WriteFile(outPath, obj, 0o644); err != nil {
			return bucketClass("write", err.Error())
		}
	}
	return ""
}

// compileUnit is compileOneForBucket with the sweep's settings. It writes the
// object to outPath unless that is empty.
func compileUnit(unit muslUnit, opts sweepOptions, outPath string) (class string) {
	srcPath := unit.src
	defer func() {
		if r := recover(); r != nil {
			class = bucketClass("panic", fmt.Sprint(r))
		}
	}()

	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return bucketClass("read", err.Error())
	}
	pp := newPreprocessorStdInc(opts.includes, unit.defines, opts.noStdInc)
	pp.lineMarkers = true
	if filepath.Ext(srcPath) == ".S" {
		return assembleUnit(pp, srcPath, string(raw), outPath)
	}
	src, err := pp.Preprocess(string(raw), srcPath)
	if err != nil {
		return bucketClass("preprocess", err.Error())
	}
	lex := newLexer(src, srcPath)
	yyParse(lex)
	if lex.errors > 0 {
		return bucketClass("parse", lex.firstError)
	}
	if lex.result == nil {
		return bucketClass("parse", "empty program")
	}
	if err := semCheck(lex.result, false); err != nil {
		return bucketClass("semcheck", err.Error())
	}
	irp := genIR(lex.result)
	obj, err := genObjectBytes(irp)
	if err != nil {
		return bucketClass("objgen", err.Error())
	}
	if outPath != "" {
		if err := os.WriteFile(outPath, obj, 0o644); err != nil {
			return bucketClass("write", err.Error())
		}
	}
	return ""
}

// muslCompileBaseline compiles every .c file under srcRoot with the given
// include paths and defines, and returns the bucketed report.
func muslCompileBaseline(srcRoot string, includes []string, defines []string) *muslBucketReport {
	var units []muslUnit
	filepath.WalkDir(srcRoot, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".c") {
			units = append(units, muslUnit{path, defines})
		}
		return nil
	})
	return muslCompileUnits(units, sweepOptions{includes: includes})
}

// muslCompileUnits compiles each unit, recovering from per-file panics, and
// returns the bucketed report.
func muslCompileUnits(units []muslUnit, opts sweepOptions) *muslBucketReport {
	rep := &muslBucketReport{Bucket: map[string][]string{}}
	for _, u := range units {
		rep.Total++
		if class := compileUnit(u, opts, ""); class != "" {
			rep.Bucket[class] = append(rep.Bucket[class], u.src)
		} else {
			rep.Passed++
		}
	}
	return rep
}
