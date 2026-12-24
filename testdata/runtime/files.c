/* The calls of <sys/stat.h> and <unistd.h> on files, directories and links. */
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

static void result(const char *what, long r) {
    printf("%s %ld %d\n", what, r, r < 0 ? errno : 0);
}

static void shown(const char *what, int r, const struct stat *s) {
    if (r) {
        result(what, r);
        return;
    }
    printf("%s reg %d dir %d lnk %d fifo %d mode %o size %ld links %d\n", what, S_ISREG(s->st_mode), S_ISDIR(s->st_mode),
           S_ISLNK(s->st_mode), S_ISFIFO(s->st_mode), (int)s->st_mode & 07777,
           S_ISREG(s->st_mode) ? (long)s->st_size : 0, S_ISREG(s->st_mode) ? (int)s->st_nlink : 0);
}

int main(void) {
    struct stat s, t;
    umask(002); // not that of the shell
    printf("umask %o\n", umask(022));
    printf("umask %o\n", umask(022));

    result("mkdir", mkdir("d", 0777));
    result("mkdir again", mkdir("d", 0777));
    shown("stat d", stat("d", &s), &s);
    result("chdir", chdir("d"));
    char cwd[4096];
    char *p = getcwd(cwd, sizeof cwd);
    printf("getcwd %d ends %s\n", p == cwd, p ? strrchr(p, '/') : "");
    char *own = getcwd(NULL, 0);
    printf("getcwd null %d\n", own && !strcmp(own, cwd));
    free(own);
    result("getcwd short", getcwd(cwd, 2) ? 0 : -1);
    result("getcwd none", getcwd(cwd, 0) ? 0 : -1);

    int fd = open("f", O_CREAT | O_RDWR, 0666);
    write(fd, "hello, world", 12);
    shown("fstat", fstat(fd, &s), &s);
    printf("mine %d %d block %d\n", s.st_uid == geteuid(), s.st_gid == getegid(), s.st_blksize > 0);
    printf("times %d %d\n", s.st_mtime > 1700000000, s.st_mtim.tv_nsec < 1000000000);
    result("fsync", fsync(fd));
    result("fdatasync", fdatasync(fd));
    result("ftruncate", ftruncate(fd, 5));
    result("fchmod", fchmod(fd, 0640));
    result("fchown", fchown(fd, -1, -1));
    struct timespec times[2] = {{1000, 1}, {2000, 2}};
    result("futimens", futimens(fd, times));
    fstat(fd, &s);
    printf("set times %ld %ld %ld\n", (long)s.st_atime, (long)s.st_mtime, (long)s.st_mtim.tv_nsec);
    result("pwrite", pwrite(fd, "J", 1, 0));
    char buf[16] = "";
    result("pread", pread(fd, buf, sizeof buf - 1, 1));
    printf("read %s\n", buf);
    printf("offset %ld\n", (long)lseek(fd, 0, SEEK_CUR));
    close(fd);

    result("truncate", truncate("f", 8));
    result("chmod", chmod("f", 0604));
    shown("stat f", stat("f", &s), &s);
    result("utimensat", utimensat(AT_FDCWD, "f", times, 0));
    result("chown", chown("f", -1, -1));

    result("link", link("f", "hard"));
    result("linkat", linkat(AT_FDCWD, "f", AT_FDCWD, "hard2", 0));
    result("symlink", symlink("f", "soft"));
    result("symlinkat", symlinkat("nowhere", AT_FDCWD, "dangling"));
    result("lchown", lchown("soft", -1, -1));
    result("fchownat", fchownat(AT_FDCWD, "f", -1, -1, 0));
    shown("stat soft", stat("soft", &t), &t);
    printf("same file %d\n", t.st_ino == s.st_ino && t.st_dev == s.st_dev);
    shown("lstat soft", lstat("soft", &t), &t);
    shown("fstatat", fstatat(AT_FDCWD, "soft", &t, AT_SYMLINK_NOFOLLOW), &t);
    shown("stat dangling", stat("dangling", &t), &t);
    memset(buf, 0, sizeof buf);
    result("readlink", readlink("dangling", buf, sizeof buf - 1));
    printf("to %s\n", buf);
    result("readlinkat", readlinkat(AT_FDCWD, "soft", buf, sizeof buf));
    result("readlink file", readlink("f", buf, sizeof buf));

    result("access", access("f", R_OK | W_OK));
    result("access x", access("f", X_OK));
    result("access absent", access("absent", F_OK));
    result("faccessat", faccessat(AT_FDCWD, "f", F_OK, 0));
    result("faccessat eaccess", faccessat(AT_FDCWD, "f", R_OK, AT_EACCESS));

    result("rename", rename("hard", "moved"));
    result("renameat", renameat(AT_FDCWD, "moved", AT_FDCWD, "hard"));
    result("rename absent", rename("absent", "x"));

    result("mkfifo", mkfifo("pipe", 0600));
    result("mkfifoat", mkfifoat(AT_FDCWD, "pipe2", 0600));
    result("mknod", mknod("node", S_IFIFO | 0600, 0));
    result("mknodat", mknodat(AT_FDCWD, "node2", S_IFREG | 0600, 0));
    shown("stat pipe", stat("pipe", &t), &t);
    shown("stat node2", stat("node2", &t), &t);
    result("mkdirat", mkdirat(AT_FDCWD, "e", 0700));
    result("rmdir full", rmdir("../d"));
    result("unlinkat dir", unlinkat(AT_FDCWD, "e", AT_REMOVEDIR));
    result("fchdir absent", fchdir(-1));
    fd = open("..", O_RDONLY | O_DIRECTORY);
    result("fchdir", fchdir(fd));
    close(fd);

    const char *names[] = {"d/f", "d/hard", "d/hard2", "d/soft", "d/dangling", "d/pipe", "d/pipe2", "d/node", "d/node2"};
    for (int i = 0; i < 9; i++)
        if (unlink(names[i]))
            result(names[i], -1);
    result("rmdir", rmdir("d"));
    result("stat gone", stat("d", &s));
    sync();
    return 0;
}
