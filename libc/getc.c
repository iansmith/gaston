/* getc — picolibc's <stdio.h> makes it a macro, which leaves fgetc.c with no
 * function to define, so a program that declares getc itself cannot link. */

struct __file;
extern int fgetc(struct __file *);

int getc(struct __file *stream) { return fgetc(stream); }
