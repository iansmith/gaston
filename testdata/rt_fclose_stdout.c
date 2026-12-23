/* fclose on the standard streams: their FILE structs are static, so closing
 * one must flush it without handing the struct to free. */
typedef struct _IO_FILE FILE;
extern FILE *stdin, *stdout;
extern int printf(const char *fmt, ...);
extern int fclose(FILE *f);
extern FILE *fopen(const char *path, const char *mode);
extern FILE *freopen(const char *path, const char *mode, FILE *f);
extern int fgetc(FILE *f);

int main(void) {
    FILE *f;
    if (fclose(stdin) != 0) return 1;
    printf("before\n");
    printf("partial");
    if (fclose(stdout) != 0) return 2;

    /* A standard stream moved to a file and then closed. */
    if (!freopen("out.txt", "w", stdout)) return 3;
    printf("x");
    if (fclose(stdout) != 0) return 4;
    f = fopen("out.txt", "r");
    if (!f || fgetc(f) != 'x') return 5;
    if (fclose(f) != 0) return 6;
    return 42;
}
