/* getline and getdelim: whole lines of any length, the last one with or
   without its delimiter, and -1 when nothing is left. */
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static void lines(FILE *f, int delim)
{
    char *line = NULL;
    size_t size = 99; /* of no buffer: it does not count */
    ssize_t n;
    while ((n = delim == '\n' ? getline(&line, &size, f) : getdelim(&line, &size, delim, f)) != -1) {
        printf("%ld %d %d [", (long)n, (int)strlen(line), size > (size_t)n);
        for (ssize_t i = 0; i < n && i < 40; i++)
            putchar(line[i] == '\n' ? '/' : line[i] ? line[i] : '.');
        printf("]\n");
    }
    printf("end %d eof %d err %d\n", (int)n, feof(f) != 0, ferror(f) != 0);
    free(line);
}

static void text(const char *s, size_t len, int delim)
{
    FILE *f = fopen("t", "w+");
    fwrite(s, 1, len, f);
    rewind(f);
    lines(f, delim);
    fclose(f);
}

int main(void)
{
    text("a\n\nlast", 7, '\n');
    text("a\n", 2, '\n');
    text("", 0, '\n');
    text("k=v;x\ny;", 8, ';');
    text("n\0m\nz", 5, '\n');
    text("\377\376\377", 3, 0xfe);

    /* A line longer than any first buffer, and each length around a growth. */
    static char big[5000];
    memset(big, 'b', sizeof big);
    big[sizeof big - 1] = '\n';
    text(big, sizeof big, '\n');
    for (int len = 126; len <= 129; len++) {
        big[len - 1] = '\n';
        text(big, len, '\n');
        big[len - 1] = 'b';
    }

    /* A buffer of the caller's that is too small. */
    char *line = malloc(1);
    size_t size = 1;
    printf("stdin %ld", (long)getline(&line, &size, stdin));
    printf(" [%s] %d\n", line, size > 4);
    free(line);

    lines(stdin, '\n');

    /* Last: whether this marks the stream differs between the libraries. */
    errno = 0;
    ssize_t n = getline(NULL, &size, stdin);
    printf("null %d %d\n", (int)n, errno == EINVAL);
    return 0;
}
