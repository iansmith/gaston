/* A prototype counts for the calls that follow it, whether a declaration
   without one comes before or after it. */
int printf(const char *, ...);

double half();
double half(double);
double third(double);
double third();
long wide();
long wide(long, double);

int main(void) {
    int three = 3;
    printf("%g %g %ld\n", half(three), third(three), wide(-1, three));
    return 0;
}

double half(double x) { return x / 2; }
double third(double x) { return x / 3; }
long wide(long a, double b) { return a * 10 + (long)b; }
