/* stdio.h — gaston's <stdio.h>, both as libc/stdio.h and as the built-in header. */
#ifndef _STDIO_H
#define _STDIO_H
typedef unsigned long size_t;
typedef struct _IO_FILE FILE;
extern FILE *stdin;
extern FILE *stdout;
extern FILE *stderr;
#define EOF (-1)
int printf(const char *fmt, ...);
int fprintf(FILE *stream, const char *fmt, ...);
int sprintf(char *buf, const char *fmt, ...);
int snprintf(char *buf, size_t n, const char *fmt, ...);
int vprintf(const char *fmt, __builtin_va_list ap);
int vfprintf(FILE *stream, const char *fmt, __builtin_va_list ap);
int vsnprintf(char *buf, size_t n, const char *fmt, __builtin_va_list ap);
int puts(const char *s);
int fputs(const char *s, FILE *stream);
int fputc(int c, FILE *stream);
int putchar(int c);
int fflush(FILE *stream);
FILE *fopen(const char *path, const char *mode);
int fclose(FILE *f);
size_t fread(void *buf, size_t size, size_t n, FILE *f);
size_t fwrite(const void *buf, size_t size, size_t n, FILE *f);
typedef long fpos_t;
#define NULL 0
#define _IOFBF 0
#define _IOLBF 1
#define _IONBF 2
#define BUFSIZ 512
#define FOPEN_MAX 16
#define FILENAME_MAX 4096
#define L_tmpnam 8
#define TMP_MAX 238328
#define SEEK_SET 0
#define SEEK_CUR 1
#define SEEK_END 2
int   remove(const char *path);
int   rename(const char *from, const char *to);
FILE *tmpfile(void);
char *tmpnam(char *s);
FILE *freopen(const char *path, const char *mode, FILE *stream);
void  setbuf(FILE *stream, char *buf);
int   setvbuf(FILE *stream, char *buf, int mode, size_t size);
int   fscanf(FILE *stream, const char *fmt, ...);
int   scanf(const char *fmt, ...);
int   sscanf(const char *s, const char *fmt, ...);
int   vfscanf(FILE *stream, const char *fmt, __builtin_va_list ap);
int   vscanf(const char *fmt, __builtin_va_list ap);
int   vsscanf(const char *s, const char *fmt, __builtin_va_list ap);
int   vsprintf(char *buf, const char *fmt, __builtin_va_list ap);
int   fgetc(FILE *stream);
char *fgets(char *s, int n, FILE *stream);
int   getc(FILE *stream);
int   getchar(void);
int   putc(int c, FILE *stream);
int   ungetc(int c, FILE *stream);
int   fgetpos(FILE *stream, fpos_t *pos);
int   fsetpos(FILE *stream, const fpos_t *pos);
int   fseek(FILE *stream, long offset, int whence);
long  ftell(FILE *stream);
void  rewind(FILE *stream);
void  clearerr(FILE *stream);
int   feof(FILE *stream);
int   ferror(FILE *stream);
void  perror(const char *s);

#ifndef _GASTON_FEATURES
#define _GASTON_FEATURES 1
#if !defined(_GNU_SOURCE) && !defined(_BSD_SOURCE) && !defined(_DEFAULT_SOURCE) && !defined(_XOPEN_SOURCE) && \
    !defined(_POSIX_SOURCE) && !defined(_POSIX_C_SOURCE) && !defined(__STRICT_ANSI__)
#define _GASTON_BARE 1
#endif
#if defined(_GNU_SOURCE) || defined(_BSD_SOURCE) || defined(_DEFAULT_SOURCE) || defined(_GASTON_BARE)
#define _GASTON_BSD 1
#endif
#if defined(_GASTON_BSD) || defined(_XOPEN_SOURCE)
#define _GASTON_XOPEN 1
#endif
#if defined(_GASTON_XOPEN) || defined(_POSIX_SOURCE) || defined(_POSIX_C_SOURCE)
#define _GASTON_POSIX 1
#endif
#endif
#ifdef _GASTON_POSIX
int   renameat(int oldfd, const char *from, int newfd, const char *to);
#endif
#if __STDC_VERSION__ < 201112L
char *gets(char *s);
#endif
#ifdef _GASTON_POSIX
typedef long off_t;
typedef long ssize_t;
ssize_t getdelim(char **line, size_t *size, int delim, FILE *stream);
ssize_t getline(char **line, size_t *size, FILE *stream);
FILE *fmemopen(void *buf, size_t size, const char *mode);
FILE *fdopen(int fd, const char *mode);
int fileno(FILE *stream);
int fseeko(FILE *stream, off_t offset, int whence);
off_t ftello(FILE *stream);
#endif
#ifdef _GASTON_BSD
void setlinebuf(FILE *stream);
void setbuffer(FILE *stream, char *buf, size_t size);
int asprintf(char **strp, const char *fmt, ...);
int vasprintf(char **strp, const char *fmt, __builtin_va_list ap);
#endif
#endif
