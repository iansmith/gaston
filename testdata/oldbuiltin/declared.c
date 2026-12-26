/* The same with a declaration or a call before the definition. */
static int abs(a, b) int a, b; { return a; }
int isalpha(); int isalpha(c, d) int c, d; { return c; }
int isdigit(); int isdigit(c) double c; { return c; }
extern int puts(); int g(void) { return puts("a"); } int puts(s) char *s; { return 0; }
int putchar(int); int putchar(c) int c; { return c; }
extern inline int isupper(a, b) int a, b; { return 0; }
int isspace(a, b) { return 0; }
int isxdigit(a) const int a; { return 0; }
int ispunct(a) register int a; { return 0; }
int vprintf(f, v) const char *f; int v; { return 0; }
int h(void) { return islower(1); } int islower(a, b) int a, b; { return 0; }
double atan2(a, b) float a, b; { return 0; }
float sinf(a) float a; { return 0; }
float cosf(a) double a; { return 0; }
int isgraph(c) signed char c; { return 0; }
int ffsl(c) int c; { return 0; }
