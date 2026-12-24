/* pipe, dup and their siblings, and isatty. */
#define _GNU_SOURCE 1
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <unistd.h>

static void result(const char *what, long r) {
    printf("%s %ld %d\n", what, r, r < 0 ? errno : 0);
}

int main(void) {
    int p[2], q[2];
    char buf[16] = "";
    result("pipe", pipe(p));
    result("write", write(p[1], "through", 7));
    result("read", read(p[0], buf, sizeof buf - 1));
    printf("got %s\n", buf);
    result("isatty pipe", isatty(p[0]));
    result("isatty closed", isatty(999));
    result("pread pipe", pread(p[0], buf, 1, 0));

    result("pipe2", pipe2(q, O_CLOEXEC | O_NONBLOCK));
    printf("cloexec %d nonblock %d\n", fcntl(q[0], F_GETFD), !!(fcntl(q[0], F_GETFL) & O_NONBLOCK));
    result("read empty", read(q[0], buf, 1));

    int d = dup(p[1]);
    printf("dup %d\n", d > q[1]);
    result("dup2", dup2(p[1], 50));
    result("dup2 same", dup2(50, 50));
    result("dup2 closed same", dup2(999, 999));
    result("dup2 closed", dup2(999, 50));
    result("dup3", dup3(p[1], 51, O_CLOEXEC));
    printf("cloexec %d %d\n", fcntl(50, F_GETFD), fcntl(51, F_GETFD));
    result("dup3 same", dup3(51, 51, 0));
    write(50, "ab", 2);
    write(51, "cd", 2);
    write(d, "ef", 2);
    close(50);
    close(51);
    close(d);
    close(p[1]);
    for (int i = 0; i < 16; i++)
        buf[i] = 0;
    result("read all", read(p[0], buf, sizeof buf - 1));
    printf("got %s\n", buf);
    result("end", read(p[0], buf, 1));
    result("dup closed", dup(999));
    return 0;
}
