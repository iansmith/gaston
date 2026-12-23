/* putc — the function behind picolibc's putc macro; see getc.c. */

struct __file;
extern int fputc(int c, struct __file *);

int putc(int c, struct __file *stream) { return fputc(c, stream); }
