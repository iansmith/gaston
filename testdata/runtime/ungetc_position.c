/* A byte pushed back moves the file position back by one, for ftell, ftello
   and a seek from the current position (C11 7.21.7.10). */
#include <stdio.h>

static void positions(FILE *f)
{
    getc(f);
    getc(f);
    printf("%ld", ftell(f));
    ungetc('z', f);
    printf(" back %ld %ld", ftell(f), (long)ftello(f));
    printf(" then %c", getc(f));
    printf(" then %c", getc(f));

    /* The seek drops the byte and counts from before it. */
    ungetc('z', f);
    fseek(f, 0, SEEK_CUR);
    printf(" seek %ld %c", ftell(f), getc(f));
    ungetc('z', f);
    fseeko(f, 2, SEEK_CUR);
    printf(" on %ld %c\n", ftell(f), getc(f));
}

int main(void)
{
    char text[] = "abcdefgh";
    FILE *f = fopen("t", "w+");
    fputs(text, f);
    rewind(f);
    positions(f);
    fclose(f);

    f = fmemopen(text, 8, "r");
    positions(f);
    fclose(f);
    return 0;
}
