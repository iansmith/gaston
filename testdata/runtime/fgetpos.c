/* fgetpos keeps a position and fsetpos returns to it. */
#include <errno.h>
#include <stdio.h>

static void walk(FILE *f)
{
    fpos_t start, middle;
    printf("got %d", fgetpos(f, &start));
    getc(f);
    getc(f);
    ungetc('z', f);
    /* A byte pushed back has not been read. */
    printf(" %d", fgetpos(f, &middle));
    printf(" read %c", getc(f));
    while (getc(f) != EOF)
        ;
    printf(" eof %d", feof(f) != 0);
    printf(" set %d", fsetpos(f, &middle));
    printf(" eof %d at %ld", feof(f) != 0, ftell(f));
    printf(" read %c", getc(f));
    printf(" set %d", fsetpos(f, &start));
    printf(" read %c\n", getc(f));
}

int main(void)
{
    char text[] = "abcdefgh";
    FILE *f = fopen("t", "w+");
    fputs(text, f);
    rewind(f);
    walk(f);
    fclose(f);

    f = fmemopen(text, 8, "r");
    walk(f);
    fclose(f);

    /* Standard input is a pipe here, which has no position. */
    fpos_t at;
    errno = 0;
    int got = fgetpos(stdin, &at);
    printf("pipe %d %d\n", got, errno == ESPIPE);
    return 0;
}
