#define _GNU_SOURCE
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
static int form(char **out, const char *fmt, ...) {
    va_list ap;
    va_start(ap, fmt);
    int n = vasprintf(out, fmt, ap);
    va_end(ap);
    return n;
}
int main(void) {
    char mem[64] = "one two\n", line[64], *s, *t;
    FILE *f = fmemopen(mem, sizeof mem, "r+");
    printf("%d %d\n", f != NULL, fseeko(f, (off_t)4, SEEK_SET));
    printf("%s|", fgets(line, sizeof line, f) ? line : "(null)");
    printf("%ld\n", (long)ftello(f));
    fclose(f);
    int n = asprintf(&s, "%d-%s-%.2f", 42, "x", 1.5);
    int m = form(&t, "%c%lld", 'v', 1234567890123LL);
    printf("%d %s %d %s\n", n, s, m, t);
    free(s);
    free(t);
    printf("%d %d %d\n", fileno(stdin), fileno(stdout), fileno(stderr));
    fflush(stdout);
    FILE *o = fdopen(1, "w");
    static char buf[BUFSIZ];
    setbuffer(o, buf, sizeof buf);
    setlinebuf(o);
    fprintf(o, "through fdopen\n");
    fflush(o);
    return 0;
}
