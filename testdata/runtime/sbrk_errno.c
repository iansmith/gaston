/* A break that cannot be had is (void *)-1 and ENOMEM. */
#define _DEFAULT_SOURCE
#include <errno.h>
#include <stdint.h>
#include <stdio.h>
#include <unistd.h>

int main(void)
{
    errno = 0;
    void *r = sbrk(INTPTR_MAX / 2);
    printf("%d %d\n", r == (void *)-1, errno == ENOMEM);
    return 0;
}
