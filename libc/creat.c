/* creat — open to write a file that is made or emptied. */

extern int open(const char *path, int flags, ...);

int creat(const char *path, unsigned int mode) {
    return open(path, 01101, mode); /* O_WRONLY|O_CREAT|O_TRUNC */
}
