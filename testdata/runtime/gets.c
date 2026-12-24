/* gets, which C99 still has, gives a last line that has no newline. */
#include <stdio.h>
extern char *gets(char *);

int main(void)
{
    char buf[64];
    for (int i = 0; i < 4; i++) {
        if (!gets(buf)) {
            printf("null eof %d\n", feof(stdin) != 0);
            break;
        }
        printf("[%s]\n", buf);
    }
    return 0;
}
