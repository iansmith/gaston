/* kill fails with -1 and errno, raise with what is not 0. */
#include <errno.h>
#include <signal.h>
#include <stdio.h>
#include <unistd.h>

int main(void)
{
    errno = 0;
    int r = kill(getpid(), 1000);
    printf("kill signal %d %d\n", r, errno == EINVAL);
    errno = 0;
    r = kill(0x7ffffffe, 0);
    printf("kill process %d %d\n", r, errno == ESRCH);
    errno = 0;
    r = kill(getpid(), 0);
    printf("kill itself %d %d\n", r, errno);
    errno = 0;
    r = raise(1000);
    printf("raise signal %d %d\n", r != 0, errno == EINVAL);
    return 0;
}
