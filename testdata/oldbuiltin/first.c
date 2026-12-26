/* Definitions in the old style of functions that gcc has a prototype of. */
int abs(a, b) int a, b; { return a; }
int isalpha(c) char c; { return c; }
int isdigit(c) double c; { return c; }
int putchar(c) int c; { return c; }
int puts(s) char *s; { return 0; }
int strcmp(a, b) unsigned char *a, *b; { return 0; }
void exit(c) long c; { for (;;) ; }
int toupper() { return 0; }
void *malloc(n) int n; { return 0; }
int printf(f) const char *f; { return 0; }
int sprintf(b, f, x) char *b; const char *f; int x; { return 0; }
double fabs(x) float x; { return x; }
char *strcpy(d, s) char *d; int s; { return d; }
long labs(a) int a; { return a; }
void *memset(p, c, n) void *p; char c; unsigned long n; { return p; }
static int ffs(a, b) long a; int b; { return a; }
int strncmp(a, b, n) const char *a, *b; int n; { return 0; }
int isupper(c) unsigned c; { return c; }
int isspace(c) enum { X } c; { return c; }
int islower(c, d) short c; int d; { return c; }
int memcmp(a, b, n) char *a, *b; unsigned long n; { return 0; }
void *calloc(a, b) unsigned long a; long b; { return 0; }
int strlen(s) char *s; { return 0; }
int mine(a) int a; { return a; }
int tolower(c) _Bool c; { return c; }
int isprint(c) struct { int x; } c; { return 0; }
int iscntrl(c, d, e) double c; long d; char *e; { return 0; }
struct after { int x; };
