/* stdio.cm — gaston low-level I/O helpers.
 *
 * These are the old test-helper functions (output, input, print_char,
 * print_string, print_double) reimplemented on top of real POSIX syscalls
 * and picolibc's printf.  They exist so that the ~200 existing test programs
 * continue to work without modification.
 *
 * Also provides __stdio_print_long used internally by other libc code.
 */

/* Forward declarations — provided by picolibc and our POSIX stubs */
extern long read(int fd, void *buf, long count);
extern long write(int fd, void *buf, long count);

/* The helpers write straight to fd 1, so whatever printf has buffered for
 * stdout goes out first. */
struct __file;
extern struct __file *stdout;
extern int fflush(struct __file *);

/* ---- output(long) --- print integer followed by newline to stdout ------- */

void output(long x) {
    char buf[24];
    char *p = buf + 23;
    /* The magnitude as unsigned: -LONG_MIN does not fit in a long. */
    unsigned long val = x < 0 ? 0UL - (unsigned long)x : (unsigned long)x;

    *p = '\n';
    do {
        *--p = (char)(val % 10 + '0');
        val = val / 10;
    } while (val);
    if (x < 0) {
        *--p = '-';
    }
    fflush(stdout);
    write(1, p, (long)(buf + 24 - p));
}

/* ---- input() ---- read one integer from stdin --------------------------- */

int input(void) {
    char buf[1];
    long val;
    int neg;
    long n;

    val = 0;
    neg = 0;

    /* skip whitespace */
    while (1) {
        n = read(0, buf, 1);
        if (n <= 0) { return 0; }
        if (buf[0] != ' ' && buf[0] != '\n' && buf[0] != '\r' && buf[0] != '\t') { break; }
    }

    /* sign */
    if (buf[0] == '-') {
        neg = 1;
        n = read(0, buf, 1);
        if (n <= 0) { return 0; }
    } else if (buf[0] == '+') {
        n = read(0, buf, 1);
        if (n <= 0) { return 0; }
    }

    /* digits */
    while (buf[0] >= '0' && buf[0] <= '9') {
        val = val * 10 + (buf[0] - '0');
        n = read(0, buf, 1);
        if (n <= 0) { break; }
    }

    if (neg) { val = 0 - val; }
    return (int)val;
}

/* ---- print_char(int) ---- write one character to stdout ----------------- */

void print_char(int c) {
    char buf[1];
    buf[0] = (char)c;
    fflush(stdout);
    write(1, buf, 1);
}

/* ---- print_string(char*) ---- write null-terminated string to stdout ---- */

void print_string(char *s) {
    int len;
    fflush(stdout);
    len = 0;
    while (s[len] != 0) {
        len = len + 1;
    }
    write(1, s, len);
}

/* ---- print_double(double) ---- print double with "%f\n" format ---------- */

/* Forward declaration — provided by printf.cm */
extern int printf(char *fmt, ...);

void print_double(double x) {
    printf("%f\n", x);
}

/* ---- __stdio_print_long ---- print long decimal without newline --------- */

void __stdio_print_pos(unsigned long n) {
    if (n >= 10) {
        __stdio_print_pos(n / 10);
    }
    print_char((int)(n % 10 + 48));
}

void __stdio_print_long(long n) {
    if (n < 0) {
        print_char('-');
        __stdio_print_pos(0UL - (unsigned long)n);
    } else {
        __stdio_print_pos(n);
    }
}
