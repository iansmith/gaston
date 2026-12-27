/* What testdata/pic/symbols.c refers to and does not define, and a start. */
#define H __attribute__((visibility("hidden")))
#define P __attribute__((visibility("protected")))
#define W __attribute__((weak))
#ifdef HIDDEN
H int hext = 3;
W H int whext = 4;
H int fhext(void) { return 5; }
W H int fwhext(void) { return 6; }
H __thread int thext = 7;
#endif
#ifdef SHOWN
char padding[70001] = { 1 };
int ext = 1;
P int pext = 2;
W int wext = 8;
int fext(void) { return 9; }
P int fpext(void) { return 10; }
W int fwext(void) { return 11; }
__thread char tpad[4099] = { 1 };
__thread _Alignas(32) int text = 12;
W __thread int twext = 13;
#endif
#ifdef MAIN
int *a_text(void), *a_ext(void), *a_thext(void); int c_fext(void);
extern int second_name_of_ext __attribute__((alias("ext_here")));
int ext_here = 5;
int main(void) { return *a_text() + *a_ext() + *a_thext() + c_fext() + second_name_of_ext; }
#endif
#ifdef START
int main(void);
void _start_c(long *sp) { main(); for (;;) ; }
#endif
