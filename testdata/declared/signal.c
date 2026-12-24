#define _GNU_SOURCE
#include <signal.h>
#include <stdio.h>
/* psignal writes to standard error, which is not compared. */
int main(void) {
    psignal(SIGINT, "got");
    puts("returned");
    return 0;
}
