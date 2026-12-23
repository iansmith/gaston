/* tmpnam, fopen, putc, getc and remove on a real file, then getc and putc on
 * the standard streams. */
typedef struct __file FILE;
extern FILE *stdin;
extern FILE *stdout;
extern char *tmpnam(char *s);
extern int open(const char *path, int flags, int mode);
extern int close(int fd);
extern FILE *fopen(const char *path, const char *mode);
extern int fclose(FILE *f);
extern int remove(const char *path);
extern int getc(FILE *f);
extern int putc(int c, FILE *f);
extern int printf(const char *fmt, ...);
extern int errno;

int main(void) {
    char name[64];
    FILE *f;
    int fd, c, gone, again;

    if (tmpnam(name) == 0) return 1;
    fd = open(name, 1 | 64, 420); /* O_WRONLY | O_CREAT, 0644 */
    if (fd < 0) return 2;
    close(fd);
    f = fopen(name, "w");
    if (f == 0) return 3;
    putc('o', f);
    putc('k', f);
    fclose(f);
    f = fopen(name, "r");
    if (f == 0) return 4;
    while ((c = getc(f)) != -1)
        putc(c, stdout);
    fclose(f);
    gone = remove(name);
    again = remove(name);
    printf("%d %d %d\n", gone, again, errno);

    while ((c = getc(stdin)) != -1)
        putc(c, stdout);
    return 0;
}
