package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gaston/internal/rundir"
)

// libc-test is built by its own Makefile, so that its rules and per-test .mk
// overrides apply as they stand. This program is the Makefile's CC and AR: it
// drops the gcc-only flags and drives gaston, or GNU ld for hybrid links.

// ccEnv names the environment variable with the JSON ccConfig.
const ccEnv = "LIBCTEST_CC"

// linkSuffix is added to a program's path to get its link manifest: the object
// and archive inputs, one per line.
const linkSuffix = ".link"

type ccConfig struct {
	Gaston  string
	Flags   []string // musl as installed (muslsrc.UserFlags)
	Timeout time.Duration

	// Pure links: gaston -musl with these.
	CRT1    string
	Libmusl string

	// Hybrid links, used when GNU is set.
	GNU *gnuLink

	// GastonLD makes gaston's linker do the hybrid links.
	GastonLD bool

	// ReferenceCC, when set, compiles and archives in gaston's place: the
	// reference's musl-gcc, with the command line libc-test's rules give it.
	ReferenceCC string

	// Driver, when set, compiles and links with the rules' command lines as
	// they are (dynamic.go), after the options of DriverCompile or DriverLink.
	Driver, DriverCompile, DriverLink []string
	DriverAR                          string // the archiver, gaston's if empty
}

// gnuLink is how a program is linked by GNU ld through gcc: Start, the
// program's inputs, the libraries of Group, End.
type gnuLink struct {
	Start []string
	Group []string
	End   []string
}

func (g *gnuLink) args(out string, inputs []string) []string {
	args := []string{"-static", "-no-pie", "-nostdlib", "-o", out}
	args = append(args, g.Start...)
	args = append(args, inputs...)
	args = append(args, "-Wl,--start-group")
	args = append(args, g.Group...)
	args = append(args, "-lgcc", "-lgcc_eh", "-Wl,--end-group")
	return append(args, g.End...)
}

// gastonArgs is the same link by gaston's linker, which emits the entry point
// and musl's routines itself. libc.a needs no crti.o and crtn.o: they hold the
// frames of _init and _fini, which gaston's linker does not assemble from
// pieces, and musl has empty defaults for both.
func (g *gnuLink) gastonArgs(out, libgcc string, inputs []string) []string {
	args := []string{"-musl", "-link", "-o", out}
	for _, list := range [][]string{g.Start, inputs, g.Group, {libgcc}, g.End} {
		for _, f := range list {
			switch base := filepath.Base(f); {
			case strings.HasPrefix(f, "-Wl,"), base == "crti.o", base == "crtn.o", base == primLibName:
			default:
				args = append(args, f)
			}
		}
	}
	return args
}

// ccCommand is a parsed compiler command line.
type ccCommand struct {
	compile, preprocess bool
	out                 string
	includes, defines   []string
	std                 string // the -std= flag, or empty
	pedantic            bool   // -pedantic-errors
	inputs              []string
}

// parseCC splits a command line written for gcc. Flags that only gcc
// understands are dropped; a flag that is not known either way is an error, so
// that nothing which changes the meaning of a test is silently ignored.
func parseCC(args []string) (ccCommand, error) {
	var c ccCommand
	for i := 0; i < len(args); i++ {
		a := args[i]
		value := func() (string, error) {
			if len(a) > 2 {
				return a[2:], nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s needs a value", a)
			}
			i++
			return args[i], nil
		}
		var err error
		var v string
		switch {
		case a == "-c":
			c.compile = true
		case a == "-E":
			c.preprocess = true
		case a == "-" || !strings.HasPrefix(a, "-"):
			c.inputs = append(c.inputs, a)
		case strings.HasPrefix(a, "-o"):
			c.out, err = value()
		case strings.HasPrefix(a, "-I"):
			v, err = value()
			c.includes = append(c.includes, v)
		case strings.HasPrefix(a, "-D"):
			v, err = value()
			c.defines = append(c.defines, v)
		case a == "-pedantic-errors":
			c.pedantic = true
		case strings.HasPrefix(a, "-std="):
			c.std = a
		case strings.HasPrefix(a, "-l"):
			// Every library libc-test names is part of libc.a.
			_, err = value()
		case strings.HasPrefix(a, "-W"), strings.HasPrefix(a, "-f"),
			a == "-w", a == "-g", a == "-pipe", a == "-static", a == "-pthread":
		default:
			err = fmt.Errorf("unknown compiler flag %s", a)
		}
		if err != nil {
			return c, err
		}
	}
	return c, nil
}

// runCC is the CC of the libc-test build.
func runCC(args []string, stdout, stderr io.Writer) error {
	var cfg ccConfig
	if err := json.Unmarshal([]byte(os.Getenv(ccEnv)), &cfg); err != nil {
		return fmt.Errorf("%s: %w", ccEnv, err)
	}
	if cfg.Driver != nil {
		return cfg.runDriver(args, stdout, stderr)
	}
	c, err := parseCC(args)
	if err != nil {
		return err
	}
	if (c.compile || c.preprocess) && cfg.ReferenceCC != "" {
		return runTool(cfg.Timeout, stdout, stderr, cfg.ReferenceCC, args...)
	}
	if c.compile || c.preprocess {
		if len(c.inputs) != 1 {
			return fmt.Errorf("want one source, have %q", c.inputs)
		}
		var g []string
		if c.std != "" {
			g = append(g, c.std)
		}
		if c.pedantic {
			g = append(g, "-pedantic-errors")
		}
		// The command line's directories are searched first.
		for _, dir := range c.includes {
			g = append(g, "-I", dir)
		}
		g = append(g, cfg.Flags...)
		for _, d := range c.defines {
			g = append(g, "-D", d)
		}
		if c.preprocess {
			g = append(g, "-E")
		} else {
			g = append(g, "-c", "-o", c.out)
		}
		return runTool(cfg.Timeout, stdout, stderr, cfg.Gaston, append(g, c.inputs[0])...)
	}

	if c.out == "" {
		return errors.New("link without -o")
	}
	if err := os.WriteFile(c.out+linkSuffix, []byte(strings.Join(c.inputs, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	var missing []string
	for _, in := range c.inputs {
		if _, err := os.Stat(in); err != nil {
			missing = append(missing, in)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing inputs: %s", strings.Join(missing, " "))
	}
	return cfg.link(c.out, c.inputs, stdout, stderr)
}

// link links a program from the inputs libc-test's rules name.
func (cfg *ccConfig) link(out string, inputs []string, stdout, stderr io.Writer) error {
	if cfg.GNU != nil && cfg.GastonLD {
		libgcc, err := gccFile("libgcc.a")
		if err != nil {
			return err
		}
		return runTool(cfg.Timeout, stdout, stderr, cfg.Gaston, cfg.GNU.gastonArgs(out, libgcc, inputs)...)
	}
	if cfg.GNU != nil {
		return runTool(cfg.Timeout, stdout, stderr, "gcc", cfg.GNU.args(out, inputs)...)
	}
	g := []string{"-musl", "-link", "-o", out, cfg.CRT1}
	g = append(append(g, inputs...), cfg.Libmusl)
	return runTool(cfg.Timeout, stdout, stderr, cfg.Gaston, g...)
}

// runAR is the AR of the libc-test build ("ar rc archive objects...").
// Objects that were not built are left out, so that the tests which do not
// need them still link.
func runAR(args []string) error {
	var cfg ccConfig
	if err := json.Unmarshal([]byte(os.Getenv(ccEnv)), &cfg); err != nil {
		return fmt.Errorf("%s: %w", ccEnv, err)
	}
	if len(args) < 2 {
		return errors.New("ar: want flags, archive and objects")
	}
	var objs []string
	for _, o := range args[2:] {
		if _, err := os.Stat(o); err == nil {
			objs = append(objs, o)
		}
	}
	if len(objs) == 0 {
		return errors.New("ar: none of the objects was built")
	}
	// GNU ld needs an ar with its symbol index.
	if cfg.GNU != nil || cfg.DriverAR != "" {
		return runTool(cfg.Timeout, io.Discard, os.Stderr, "ar", append([]string{"rcs", args[1]}, objs...)...)
	}
	return runTool(cfg.Timeout, io.Discard, os.Stderr, cfg.Gaston, append([]string{"-ar", "-o", args[1]}, objs...)...)
}

// runTool runs one tool under a time limit.
func runTool(limit time.Duration, stdout, stderr io.Writer, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	_, err := rundir.Run(func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, name, args...)
		// The Makefile preprocesses options.h.in from standard input.
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
		cmd.WaitDelay = time.Second
		return cmd
	})
	if rundir.CannotStart(err) {
		fmt.Fprintf(stderr, "libctest: cannot start %s: %v\n", name, err)
	}
	if ctx.Err() != nil {
		fmt.Fprintf(stderr, "%s: timed out after %s\n", name, limit)
	}
	return err
}
