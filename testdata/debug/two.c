/* The other file of one.c. */
struct point { int x, y; const char *name; };
extern struct point origin;
int calls = 7;

int other(struct point *p, int n) {
    int sum = 0;
    for (int i = 0; i < n; i++)
        sum += p->x * i + origin.y;
    calls++;
    return sum;
}
