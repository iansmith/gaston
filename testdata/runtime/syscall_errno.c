/* The calls on descriptors and files fail with -1 and errno. */
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

static void show(const char *what, long r)
{
    const char *e = "other";
    if (errno == 0)
        e = "0";
#define IS(x) if (errno == x) e = #x
    IS(EBADF);
    IS(ENOENT);
    IS(EEXIST);
    IS(EINVAL);
    IS(ESPIPE);
    IS(EFAULT);
    IS(EISDIR);
    IS(ENOTDIR);
    printf("%s %ld %s\n", what, r, e);
    errno = 0;
}

int main(void)
{
    char c = 'x';
    errno = 0;
    show("read bad", read(77, &c, 1));
    show("read address", read(0, (void *)1, 1));
    show("write bad", write(77, &c, 1));
    show("write address", write(1, (void *)1, 1));
    show("write read-only", write(open("t", O_RDONLY | O_CREAT, 0600), &c, 1));
    show("close bad", close(77));
    show("lseek bad", lseek(77, 0, SEEK_SET));
    show("lseek pipe", lseek(0, 0, SEEK_CUR));
    show("lseek whence", lseek(open("t", O_RDONLY), 0, 99));
    show("open missing", open("none", O_RDONLY));
    show("open exists", open("t", O_CREAT | O_EXCL | O_WRONLY, 0600));
    show("open directory", open(".", O_WRONLY));
    show("unlink missing", unlink("none"));
    show("unlink under a file", unlink("t/none"));
    show("remove missing", remove("none"));
    /* Success returns what was done and leaves errno alone. */
    show("read", read(0, &c, 1));
    show("got", c);
    show("close", close(0));
    show("unlink", unlink("t"));
    return 0;
}
