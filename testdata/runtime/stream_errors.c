/* A read or a write that fails marks the stream and says why in errno; it is
   not the end of the file. */
#include <errno.h>
#include <stdio.h>

static void state(const char *what, int failed, int why, FILE *f)
{
    printf("%s %d %d eof %d err %d\n", what, failed, why, feof(f) != 0, ferror(f) != 0);
    clearerr(f);
    errno = 0;
}

int main(void)
{
    char buf[64];
    /* A directory opens for reading and cannot be read. */
    FILE *f = fopen(".", "r");
    if (!f)
        return 1;
    errno = 0;
    int c = getc(f);
    state("getc", c == EOF, errno == EISDIR, f);
    char *line = fgets(buf, sizeof buf, f);
    state("fgets", line == NULL, errno == EISDIR, f);
    size_t n = fread(buf, 1, sizeof buf, f);
    state("fread", n == 0, errno == EISDIR, f);
    fclose(f);

    /* A device that is full takes nothing. */
    f = fopen("/dev/full", "w");
    if (!f)
        return 1;
    fputs("x", f);
    errno = 0;
    int r = fflush(f);
    state("fflush", r == EOF, errno == ENOSPC, f);
    setvbuf(f, NULL, _IONBF, 0);
    errno = 0;
    r = fputc('x', f);
    state("fputc", r == EOF, errno == ENOSPC, f);
    r = fputs("abc", f);
    state("fputs", r == EOF, errno == ENOSPC, f);
    n = fwrite("abc", 1, 3, f);
    state("fwrite", n == 0, errno == ENOSPC, f);
    r = fprintf(f, "%d", 12);
    state("fprintf", r < 0, errno == ENOSPC, f);
    fclose(f);

    f = fopen("/dev/full", "w");
    fputs("x", f);
    errno = 0;
    r = fclose(f);
    printf("fclose %d %d\n", r == EOF, errno == ENOSPC);
    return 0;
}
