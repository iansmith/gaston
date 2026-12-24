/* A stream on a pipe has no position: -1 and ESPIPE from all that ask. */
#include <errno.h>
#include <stdio.h>

int main(void)
{
    fpos_t at;
    errno = 0;
    long r = ftell(stdin);
    printf("ftell %ld %d\n", r, errno == ESPIPE);
    errno = 0;
    r = ftello(stdin);
    printf("ftello %ld %d\n", r, errno == ESPIPE);
    errno = 0;
    r = fseek(stdin, 0, SEEK_SET);
    printf("fseek %ld %d\n", r, errno == ESPIPE);
    errno = 0;
    r = fgetpos(stdin, &at);
    printf("fgetpos %ld %d\n", r, errno == ESPIPE);
    return 0;
}
