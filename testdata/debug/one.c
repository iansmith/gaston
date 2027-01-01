/* Two files with debug information (debugsections_test.go, macldwarf_test.go).
   Nothing of a C library is used: the status of the program is the answer. */
struct point { int x, y; const char *name; };
struct point origin = {1, 2, "origin"};
static int count;
int other(struct point *p, int n);

static int square(int a) {
    int b = a * a;
    count += b;
    return b;
}

int main(void) {
    struct point p = {3, 4, "p"};
    int r = square(5);
    r += other(&p, 4);
    return r == 51 && count == 25 ? 0 : 1;
}
