package main

import (
	"fmt"
	"strings"
)

// cStandard is the C standard chosen with -std=. It affects the preprocessor
// and what inline means: the compiler accepts the same language in every mode.
type cStandard struct {
	version string // __STDC_VERSION__; empty in C90, which does not define it
	strict  bool   // -std=c99 rather than -std=gnu99: no GNU extensions that change a conforming program
}

var gnu17 = cStandard{version: "201710L"}

// cStd is the standard in use, by default the same as GCC 13's.
var cStd = gnu17

// cVersions maps the year in -std=cYY and -std=gnuYY to __STDC_VERSION__.
var cVersions = map[string]string{
	"89": "", "90": "",
	"99": "199901L", "9x": "199901L",
	"11": "201112L", "1x": "201112L",
	"17": "201710L", "18": "201710L",
	"23": "202000L", "2x": "202000L",
}

// isoVersions maps the year in -std=iso9899:YYYY to __STDC_VERSION__.
var isoVersions = map[string]string{
	"1990": "", "199409": "199409L", "1999": "199901L", "199x": "199901L",
	"2011": "201112L", "2017": "201710L", "2018": "201710L",
}

// parseCStandard returns the standard that -std=name selects.
func parseCStandard(name string) (cStandard, error) {
	if year, ok := strings.CutPrefix(name, "iso9899:"); ok {
		if version, ok := isoVersions[year]; ok {
			return cStandard{version, true}, nil
		}
	}
	year, gnu := strings.CutPrefix(name, "gnu")
	if !gnu {
		year = strings.TrimPrefix(name, "c")
	}
	if version, ok := cVersions[year]; ok && year != name {
		return cStandard{version, !gnu}, nil
	}
	return cStandard{}, fmt.Errorf("unknown C standard %q", name)
}

// gnuInline reports whether inline has the meaning GCC gave it before C99, see
// funcLinkage.
func (s cStandard) gnuInline() bool { return gnu89Inline || s.version < "199901L" }

// gnu89Inline is the option -fgnu89-inline: inline as in C90, whatever -std is.
var gnu89Inline bool

// macros returns the directives that adapt the predefined macros to the
// standard.
func (s cStandard) macros() string {
	var out strings.Builder
	if s.version != "" {
		out.WriteString("#define __STDC_VERSION__ " + s.version + "\n")
	}
	if s.gnuInline() {
		out.WriteString("#undef __GNUC_STDC_INLINE__\n#define __GNUC_GNU_INLINE__ 1\n")
	}
	if s.strict {
		out.WriteString("#define __STRICT_ANSI__ 1\n#undef linux\n#undef unix\n")
	}
	if s.version >= c2x {
		out.WriteString("#define __CHAR8_TYPE__ unsigned char\n#define __GCC_ATOMIC_CHAR8_T_LOCK_FREE 2\n")
	}
	// uchar.h and its literals came with C11; GNU C99 has them as well.
	if s.version < "199901L" || s.strict && s.version < "201112L" {
		out.WriteString("#undef __STDC_UTF_16__\n#undef __STDC_UTF_32__\n")
	}
	return out.String()
}

// trigraphs replaces trigraph sequences (C11 5.2.1.1), which GCC does only in
// the strict modes.
var trigraphs = strings.NewReplacer("??=", "#", "??(", "[", "??/", `\`, "??)", "]",
	"??'", "^", "??<", "{", "??!", "|", "??>", "}", "??-", "~")
