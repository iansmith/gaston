/* Who and where the process is, and the calls that wait. */
#include <stdio.h>
#include <string.h>
#include <unistd.h>

int main(void) {
    printf("pid %d %d\n", getpid() > 0, getppid() > 0);
    printf("uid %d gid %d\n", getuid() == geteuid(), getgid() == getegid());
    printf("group %d %d\n", getpgrp() == getpgid(0), getpgid(getpid()) == getpgrp());
    printf("session %d\n", getsid(0) == getsid(getpid()));
    printf("setpgid %d %d\n", setpgid(0, 0), getpgrp() == getpid());
    printf("setsid %d\n", setsid()); /* a group leader may not */

    char name[256];
    printf("gethostname %d %d\n", gethostname(name, sizeof name), strlen(name) > 0);

    printf("alarm %u\n", alarm(100));
    printf("alarm %d\n", alarm(0) == 100);
    printf("sleep %u usleep %d\n", sleep(0), usleep(1000));
    return 0;
}
