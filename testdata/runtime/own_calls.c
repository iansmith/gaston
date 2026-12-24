/* A program's own function of one of these names is the program's: it links,
   and it is what the program calls. */
#include <errno.h>
#include <stdio.h>

long read(int fd, void *buf, unsigned long n) { return -100 - fd; }
long lseek(int fd, long off, int whence) { return -200 - fd; }
int close(int fd) { return -300 - fd; }
int kill(int pid, int sig) { return -400 - sig; }
int unlink(const char *path) { return -500; }

int main(void)
{
    char c;
    errno = 0;
    printf("%ld %ld %d %d %d", read(1, &c, 1), lseek(2, 0, 0), close(3), kill(0, 4), unlink("x"));
    printf(" errno %d\n", errno);
    return 0;
}
