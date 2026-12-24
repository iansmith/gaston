/* fmemopen as POSIX has it: what each mode takes to be in the buffer, where it
   ends, and what reading, writing and seeking do there. */
#include <errno.h>
#include <stdio.h>
#include <string.h>

static void bytes(const char *what, const char *b, int n)
{
    printf("%s ", what);
    for (int i = 0; i < n; i++)
        putchar(b[i] ? b[i] : '.');
    printf("\n");
}

static void drain(FILE *f)
{
    int c;
    printf("read ");
    while ((c = getc(f)) != EOF)
        putchar(c ? c : '.');
    printf(" eof %d err %d\n", feof(f) != 0, ferror(f) != 0);
}

static void fresh(char *b)
{
    memcpy(b, "ab\0cd###", 8);
}

int main(void)
{
    char b[8];
    static const char *modes[] = { "r", "r+", "rb", "w", "w+", "a", "a+" };
    for (int i = 0; i < 7; i++) {
        fresh(b);
        FILE *f = fmemopen(b, 8, modes[i]);
        printf("== %s at %ld\n", modes[i], ftell(f));
        bytes("open", b, 8);
        if (modes[i][0] == 'r' || modes[i][1] == '+') {
            /* "a+" starts at the end; reading starts where it is told. */
            drain(f);
            clearerr(f);
            fseek(f, 0, SEEK_SET);
            drain(f);
        }
        clearerr(f);
        printf("seek end %d at %ld\n", fseek(f, 0, SEEK_END), ftell(f));
        fclose(f);
    }

    /* Writing: the null byte after the text, and the end of the buffer. */
    fresh(b);
    FILE *f = fmemopen(b, 8, "w");
    int put = fputs("xy", f);
    fflush(f);
    printf("put %d at %ld\n", put >= 0, ftell(f));
    bytes("w", b, 8);
    fseek(f, 0, SEEK_SET);
    fputc('z', f);
    fflush(f);
    bytes("over", b, 8);
    printf("seek end %d at %ld\n", fseek(f, 0, SEEK_END), ftell(f));
    printf("past %d\n", fseek(f, 9, SEEK_SET));
    printf("before %d\n", fseek(f, -1, SEEK_SET));
    printf("to size %d at %ld\n", fseek(f, 8, SEEK_SET), ftell(f));
    fclose(f);
    bytes("closed", b, 8);

    /* More than there is room for. */
    fresh(b);
    f = fmemopen(b, 4, "w");
    setvbuf(f, NULL, _IONBF, 0);
    size_t n = fwrite("123456", 1, 6, f);
    /* Whether that sets the error flag differs between musl and glibc. */
    printf("wrote %d at %ld\n", (int)n, ftell(f));
    fclose(f);
    bytes("full", b, 8);

    /* "a" writes at the end wherever it was told to go. */
    fresh(b);
    f = fmemopen(b, 8, "a+");
    fseek(f, 0, SEEK_SET);
    fputs("e", f);
    fflush(f);
    printf("at %ld\n", ftell(f));
    bytes("append", b, 8);
    fseek(f, 0, SEEK_SET);
    drain(f);
    fclose(f);

    /* A buffer of its own, written and read back. */
    f = fmemopen(NULL, 16, "w+");
    fputs("own text", f);
    rewind(f);
    drain(f);
    fclose(f);

    /* The wrong direction, and a mode that is none. */
    fresh(b);
    f = fmemopen(b, 8, "r");
    printf("write on r %d\n", fputc('q', f));
    fclose(f);
    f = fmemopen(b, 8, "w");
    printf("read on w %d\n", getc(f));
    fclose(f);
    errno = 0;
    f = fmemopen(b, 8, "q");
    printf("mode q %d %d\n", f == NULL, errno == EINVAL);
    return 0;
}
