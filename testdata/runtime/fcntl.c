/* creat, openat, fcntl and record locks, and the mode open passes for a file
 * made with O_CREAT or O_TMPFILE. */
#define _GNU_SOURCE 1
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <unistd.h>

/* Whether the file behind fd can be opened to write: its mode, as one who is
 * not root sees it. */
static void writable(const char *what, int fd) {
    char path[32];
    sprintf(path, "/proc/self/fd/%d", fd);
    int again = open(path, O_WRONLY);
    printf("%s writable %d %d\n", what, again >= 0, again >= 0 ? 0 : errno);
    if (again >= 0)
        close(again);
}

int main(void) {
    int fd = creat("f", 0600);
    printf("creat %d write %d\n", fd >= 0, (int)write(fd, "abcdef", 6));
    writable("0600", fd);
    close(fd);

    fd = openat(AT_FDCWD, "f", O_RDONLY);
    char buf[8] = "";
    printf("openat %d read %d %s\n", fd >= 0, (int)read(fd, buf, 6), buf);
    close(fd);

    fd = openat(AT_FDCWD, "g", O_WRONLY | O_CREAT, 0400);
    printf("openat made %d\n", fd >= 0);
    writable("0400", fd);
    close(fd);

    errno = 0;
    int r = openat(AT_FDCWD, "absent", O_RDONLY);
    printf("openat absent %d %d\n", r, errno == ENOENT);
    errno = 0;
    r = creat("no/such", 0600);
    printf("creat absent %d %d\n", r, errno == ENOENT);

    int mode;
    for (mode = 0400; mode <= 0600; mode += 0200) {
        fd = open(".", O_TMPFILE | O_RDWR, mode);
        printf("tmpfile %o %d\n", mode, fd >= 0);
        writable("tmpfile", fd);
        close(fd);
    }

    fd = open("f", O_RDWR);
    printf("getfl %d\n", fcntl(fd, F_GETFL) & O_ACCMODE);
    printf("setfl %d\n", fcntl(fd, F_SETFL, O_APPEND));
    printf("appending %d\n", !!(fcntl(fd, F_GETFL) & O_APPEND));
    printf("getfd %d\n", fcntl(fd, F_GETFD));
    printf("setfd %d\n", fcntl(fd, F_SETFD, FD_CLOEXEC));
    printf("getfd %d\n", fcntl(fd, F_GETFD));
    int copy = fcntl(fd, F_DUPFD, 20);
    printf("dupfd %d %d\n", copy, fcntl(copy, F_GETFD));
    close(copy);
    copy = fcntl(fd, F_DUPFD_CLOEXEC, 30);
    printf("dupfd_cloexec %d %d\n", copy, fcntl(copy, F_GETFD));
    close(copy);

    struct flock lock = {.l_type = F_WRLCK, .l_whence = SEEK_SET, .l_start = 1, .l_len = 3};
    printf("setlk %d\n", fcntl(fd, F_SETLK, &lock));
    /* A lock of the same process does not stand in its own way. */
    printf("getlk %d unlocked %d\n", fcntl(fd, F_GETLK, &lock), lock.l_type == F_UNLCK);
    /* One of another open file does. */
    int other = open("f", O_RDWR);
    struct flock wanted = {.l_type = F_WRLCK, .l_whence = SEEK_SET};
    r = fcntl(other, F_OFD_GETLK, &wanted);
    printf("ofd getlk %d %d start %d len %d mine %d\n", r, wanted.l_type == F_WRLCK, (int)wanted.l_start,
           (int)wanted.l_len, wanted.l_pid == getpid());
    close(other);

    printf("setown %d\n", fcntl(fd, F_SETOWN, getpid()));
    printf("getown %d\n", fcntl(fd, F_GETOWN) == getpid());

    errno = 0;
    r = fcntl(-1, F_GETFD);
    printf("fcntl -1: %d %d\n", r, errno == EBADF);
    close(fd);
    return 0;
}
