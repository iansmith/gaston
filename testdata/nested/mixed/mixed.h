struct pair { long a, b; };
struct wide { long v[4]; };
long call_long(long (*f)(int, struct pair), int n);
double call_double(double (*f)(double, float), double x);
struct wide call_wide(struct wide (*f)(int), int k);
void each(int n, void (*f)(int, void *), void *arg);
extern long sink;
int with_own(int n, int (*user)(int (*)(int), int));
int with_goto(int n, void (*user)(void (*)(int)));
