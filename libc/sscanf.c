/* sscanf.c — sscanf as glibc behaves.
 *
 * picolibc's lets integers wrap on overflow and reports some failures
 * differently. A numeric conversion collects the longest text of the right
 * shape, within the field width, and converts it with strtoll, strtoull or
 * strtod: integers saturate as under glibc.
 */

#include <stdarg.h>

extern long long strtoll(const char *s, char **end, int base);
extern unsigned long long strtoull(const char *s, char **end, int base);
extern double strtod(const char *s, char **end);
extern float strtof(const char *s, char **end);

/* The longest numeric field that is converted; glibc has no limit. */
#define NUMBER_MAX 1100

static int __sc_isws(int c) {
    return c == ' ' || (c >= '\t' && c <= '\r');
}

static int __sc_isdigit(int c) { return c >= '0' && c <= '9'; }

static int __sc_digit(int c, int base) {
    int v = 99;
    if (__sc_isdigit(c)) v = c - '0';
    else if (c >= 'a' && c <= 'z') v = c - 'a' + 10;
    else if (c >= 'A' && c <= 'Z') v = c - 'A' + 10;
    return v < base;
}

static int __sc_skipws(const char *str, int si) {
    while (__sc_isws(str[si])) si++;
    return si;
}

/* A field being collected: the input from si, at most width characters. */
struct __sc_field {
    const char *str;
    int si;
    int len;
    int width;
    char text[NUMBER_MAX + 1];
};

static int __sc_peek(struct __sc_field *f) {
    if (f->len >= f->width) return 0;
    return f->str[f->si];
}

static void __sc_take(struct __sc_field *f) {
    f->text[f->len++] = f->str[f->si++];
}

/* Takes the next character if it is c or its upper case form. */
static int __sc_accept(struct __sc_field *f, int c) {
    int p = __sc_peek(f);
    if (p == c || (c >= 'a' && c <= 'z' && p == c - 'a' + 'A')) {
        __sc_take(f);
        return 1;
    }
    return 0;
}

static void __sc_sign(struct __sc_field *f) {
    if (!__sc_accept(f, '+')) __sc_accept(f, '-');
}

static int __sc_digits(struct __sc_field *f, int base) {
    int n = 0;
    while (__sc_digit(__sc_peek(f), base)) {
        __sc_take(f);
        n++;
    }
    return n;
}

/* Collects an integer in base, 0 meaning by its prefix. It returns the base to
 * convert with, or -1 if the input holds no integer. */
static int __sc_integer(struct __sc_field *f, int base) {
    int digits = 0;
    __sc_sign(f);
    if ((base == 0 || base == 16) && __sc_accept(f, '0')) {
        digits = 1;
        if (__sc_accept(f, 'x')) base = 16; /* "0x" alone reads as 0 */
        else if (base == 0) base = 8;
    } else if (base == 0) {
        base = 10;
    }
    digits += __sc_digits(f, base);
    return digits ? base : -1;
}

/* Collects a floating-point number; reports whether the input holds one. */
static int __sc_float(struct __sc_field *f) {
    int digits = 0, base = 10, exp = 'e';
    __sc_sign(f);
    if (__sc_accept(f, 'i')) {
        if (!__sc_accept(f, 'n') || !__sc_accept(f, 'f')) return 0;
        if (__sc_accept(f, 'i'))
            return __sc_accept(f, 'n') && __sc_accept(f, 'i') &&
                   __sc_accept(f, 't') && __sc_accept(f, 'y');
        return 1;
    }
    if (__sc_accept(f, 'n'))
        return __sc_accept(f, 'a') && __sc_accept(f, 'n');
    if (__sc_accept(f, '0')) {
        digits = 1;
        if (__sc_accept(f, 'x')) {
            base = 16;
            exp = 'p';
            digits = 0;
        }
    }
    digits += __sc_digits(f, base);
    if (__sc_accept(f, '.')) digits += __sc_digits(f, base);
    if (!digits) return 0;
    /* An exponent without digits is read, and ignored, as under glibc. */
    if (__sc_accept(f, exp)) {
        __sc_sign(f);
        __sc_digits(f, 10);
    }
    return 1;
}

/* ── check whether character c is in the scanset fmt[pat_start..pat_end).
   pat_start/pat_end are byte indices into fmt (pat_end = index of closing ]).
   Handles: literal chars, ranges (x-y), and ] as first char (literal).   ── */
static int __sc_in_set(const char* fmt, int pat_start, int pat_end, int c) {
    int pi;
    pi = pat_start;
    /* ] as the very first character of the set is treated as a literal ] */
    if ((pi < pat_end) & (fmt[pi] == ']')) {
        if (c == ']') { return 1; }
        pi = pi + 1;
    }
    while (pi < pat_end) {
        /* range x-y: need at least 3 chars left and middle char is '-' */
        if ((pi + 2 < pat_end) & (fmt[pi + 1] == '-')) {
            if ((c >= fmt[pi]) & (c <= fmt[pi + 2])) { return 1; }
            pi = pi + 3;
        } else {
            if (c == fmt[pi]) { return 1; }
            pi = pi + 1;
        }
    }
    return 0;
}

/* ── the length modifier of a conversion: hh -2, h -1, none 0, l ll z j t 1,
 * L 2. It says which type the matching pointer points to. ─────────────── */
static void __sc_store_int(void* dest, int len, long v) {
    if (len == -2)      { *(char*)dest = v; }
    else if (len == -1) { *(short*)dest = v; }
    else if (len == 0)  { *(int*)dest = v; }
    else                { *(long*)dest = v; }
}

/* ── sscanf ────────────────────────────────────────────────────────────── */
int sscanf(const char *str, const char *fmt, ...) {
    va_list ap;
    int fi = 0, si = 0, count = 0, converted = 0;

    va_start(ap, fmt);
    while (fmt[fi] != 0) {
        int suppress = 0, width = 0, len = 0, c;

        /* whitespace in the format skips any in the input */
        if (__sc_isws(fmt[fi])) {
            si = __sc_skipws(str, si);
            fi++;
            continue;
        }
        if (fmt[fi] != '%') {
            if (str[si] == 0) goto input_failure;
            if (str[si] != fmt[fi]) break;
            si++;
            fi++;
            continue;
        }

        fi++;
        if (fmt[fi] == '*') {
            suppress = 1;
            fi++;
        }
        while (__sc_isdigit(fmt[fi])) width = width * 10 + (fmt[fi++] - '0');
        if (fmt[fi] == 'h') {
            len = -1;
            fi++;
            if (fmt[fi] == 'h') { len = -2; fi++; }
        } else if (fmt[fi] == 'l') {
            len = 1;
            fi++;
            if (fmt[fi] == 'l') fi++;
        } else if (fmt[fi] == 'z' || fmt[fi] == 'j' || fmt[fi] == 't') {
            len = 1;
            fi++;
        } else if (fmt[fi] == 'L') {
            len = 2;
            fi++;
        }
        c = fmt[fi];
        if (c == 0) break;
        fi++;

        /* %n stores the number of characters read and converts nothing */
        if (c == 'n') {
            if (!suppress) __sc_store_int(va_arg(ap, void *), len, si);
            continue;
        }
        if (c != 'c' && c != '[') si = __sc_skipws(str, si);
        if (str[si] == 0) goto input_failure;

        if (c == '%') {
            if (str[si] != '%') break;
            si++;
        } else if (c == 'd' || c == 'i' || c == 'u' || c == 'o' || c == 'x' ||
                   c == 'X' || c == 'p') {
            struct __sc_field f;
            int base = c == 'i' ? 0 : c == 'o' ? 8 : c == 'd' || c == 'u' ? 10 : 16;
            f.str = str;
            f.si = si;
            f.len = 0;
            f.width = width && width < NUMBER_MAX ? width : NUMBER_MAX;
            base = __sc_integer(&f, base);
            if (base < 0) break;
            f.text[f.len] = 0;
            si = f.si;
            converted = 1;
            if (!suppress) {
                long v;
                if (c == 'd' || c == 'i') v = strtoll(f.text, 0, base);
                else v = strtoull(f.text, 0, base);
                if (c == 'p') *va_arg(ap, void **) = (void *)v;
                else __sc_store_int(va_arg(ap, void *), len, v);
                count++;
            }
        } else if (c == 'f' || c == 'F' || c == 'e' || c == 'E' || c == 'g' ||
                   c == 'G' || c == 'a' || c == 'A') {
            struct __sc_field f;
            f.str = str;
            f.si = si;
            f.len = 0;
            f.width = width && width < NUMBER_MAX ? width : NUMBER_MAX;
            if (!__sc_float(&f)) break;
            f.text[f.len] = 0;
            si = f.si;
            converted = 1;
            if (!suppress) {
                if (len == 0) *va_arg(ap, float *) = strtof(f.text, 0);
                else if (len == 1) *va_arg(ap, double *) = strtod(f.text, 0);
                else *(double *)va_arg(ap, long double *) = strtod(f.text, 0); /* the low half is the value */
                count++;
            }
        } else if (c == 's') {
            char *dest = suppress ? 0 : va_arg(ap, char *);
            int n = 0;
            while (str[si] != 0 && !__sc_isws(str[si]) && (!width || n < width)) {
                if (dest) dest[n] = str[si];
                n++;
                si++;
            }
            converted = 1;
            if (dest) {
                dest[n] = 0;
                count++;
            }
        } else if (c == 'c') {
            char *dest = suppress ? 0 : va_arg(ap, char *);
            int n = 0;
            if (!width) width = 1;
            while (n < width && str[si] != 0) {
                if (dest) dest[n] = str[si];
                n++;
                si++;
            }
            converted = 1;
            if (dest) count++;
        } else if (c == '[') {
            int negate = 0, start, end, n = 0;
            char *dest;
            if (fmt[fi] == '^') { negate = 1; fi++; }
            start = fi;
            if (fmt[fi] == ']') fi++;
            while (fmt[fi] != 0 && fmt[fi] != ']') fi++;
            if (fmt[fi] == 0) break;
            end = fi++;
            dest = suppress ? 0 : va_arg(ap, char *);
            while (str[si] != 0 && (!width || n < width) &&
                   __sc_in_set(fmt, start, end, str[si]) != negate) {
                if (dest) dest[n] = str[si];
                n++;
                si++;
            }
            if (n == 0) break;
            converted = 1;
            if (dest) {
                dest[n] = 0;
                count++;
            }
        } else {
            break;
        }
    }
    va_end(ap);
    return count;

input_failure:
    /* The input ran out: EOF if nothing was converted before. */
    va_end(ap);
    return converted ? count : -1;
}
