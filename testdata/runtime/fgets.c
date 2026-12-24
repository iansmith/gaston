#include <stdio.h>
#include <string.h>

/* fgets, with what else reads at the end of a file: the end falls after a
   newline, in a line, and on nothing, in a file and on standard input. */

static void show(const char *what, const char *got, const char *buf)
{
    if (got == NULL)
        printf("%s null", what);
    else
        printf("%s [%s]", what, buf);
}

static FILE *with(const char *text)
{
    FILE *f = fopen("t", "w");
    fputs(text, f);
    fclose(f);
    return fopen("t", "r");
}

static void lines(const char *text, int size)
{
    char buf[16];
    FILE *f = with(text);
    for (int i = 0; i < 8; i++) {
        memcpy(buf, "keep", 5);
        char *got = fgets(buf, size, f);
        show("line", got, buf);
        printf(" eof %d err %d\n", feof(f) != 0, ferror(f) != 0);
        if (!got) {
            /* Nothing was read: the array is as it was. */
            printf("left [%s]\n", buf);
            break;
        }
    }
    fclose(f);
}

int main(void)
{
    char buf[16];
    lines("a\nlast", sizeof buf);
    lines("a\n", sizeof buf);
    lines("", sizeof buf);
    lines("abcdef", 4);
    lines("abc", 4);
    lines("x", 1);

    /* A character pushed back at the end is the last line. */
    FILE *f = with("q");
    getc(f);
    getc(f);
    ungetc('z', f);
    show("ungetc", fgets(buf, sizeof buf, f), buf);
    printf("\n");
    fclose(f);

    /* fread takes the same end: a part of a line, a part of an item. */
    f = with("abcde");
    char two[2][2];
    printf("fread %d eof %d\n", (int)fread(two, 2, 2, f), feof(f) != 0);
    printf("fread %d eof %d\n", (int)fread(two, 2, 2, f), feof(f) != 0);
    fclose(f);

    /* The end stays, though the file grows, until the stream is told. */
    FILE *w = fopen("g", "w");
    fputs("a", w);
    fflush(w);
    f = fopen("g", "r");
    int c1 = getc(f), c2 = getc(f);
    fputs("bc", w);
    fflush(w);
    int c3 = getc(f);
    printf("end %d %d %d eof %d", c1, c2, c3, feof(f) != 0);
    clearerr(f);
    printf(" cleared %d\n", getc(f));
    fclose(f);
    fclose(w);

    /* Standard input. */
    for (int i = 0; i < 3; i++) {
        char *got = fgets(buf, sizeof buf, stdin);
        show("stdin", got, buf);
        printf("\n");
    }
    return 0;
}
