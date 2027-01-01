/* A debugger shows the variables of this file (dwarf5_test.go has what it
   says). Nothing of a C library is used. */
typedef unsigned long count;
typedef struct node node;
struct node {
    int v;
    node *next;
    unsigned low : 3;
    int high : 7;
    union { float f; int i; };
    char name[4];
    double grid[2][3];
    int (*call)(node *, const char *, ...);
};
enum color { RED, GREEN = 5, BLUE = -1 };
enum { LIMIT = 77 };
typedef enum { ON = 1, OFF } power;
typedef int four __attribute__((vector_size(16)));
struct wide { long a[9]; };
struct hidden;

struct hidden *unknown;
int tentative[];
int tentative[3];
static const short table[] = { 1, -2, 3 };
node first = { 1, 0, 5, -3, { 1.5f }, "abc", { { 1, 2, 3 }, { 4, 5, 6 } }, 0 };
__thread int each = 4;
__attribute__((weak)) int weak = 6;
int renamed __asm__("other_name") = 12;

static long scalars(_Bool t, char c, signed char sc, short s, unsigned short us, float f, double d, enum color col, power w)
{
    volatile count many = 9;
    const volatile int *reads = &first.v;
    int *restrict alone = &first.v;
    _Atomic int shared = 7;
    __int128 huge = -5;
    _Complex double z = 1.0 + 2.0i;
    four vec = { 1, 2, 3, 4 };
    return t + c + sc + s + us + f + d + col + w + many + *reads + *alone + shared + huge + vec[1]; /* line 40 */
}

static long arrays(struct wide w, int n, int given[n])
{
    int line[n];
    long plane[n][n + 1];
    int (*to)[n] = &line;
    line[0] = given[0];
    line[1] = given[1];
    plane[1][2] = 11;
    return w.a[2] + (*to)[1] + plane[1][2]; /* line 51 */
}

static int blocks(int n)
{
    int x = 1;
    for (int i = 0; i < 2; i++) {
        long x = 10 + i;
        if (i) {
            char text[40];
            text[0] = 'a';
            text[1] = 0;
            x += text[0]; /* line 63 */
        } else {
            short other[40];
            other[0] = 7;
            x += other[0]; /* line 67 */
        }
        n += x;
    }
    n += ({ int inner = n; inner++; inner * 2; });
    {
        static int kept = 3;
        kept += n;
        n += kept; /* line 75 */
    }
    return n + x; /* line 77 */
}

static long oldstyle(c, f)
    char c;
    float f;
{
    c++;
    return c + f; /* line 85 */
}

int main(void)
{
    struct wide w = { { 1, 2, 3 } };
    int given[2] = { 7, 8 };
    long sum = scalars(1, 'x', -4, -2, 65535, 1.5f, 2.5, BLUE, OFF);
    sum += arrays(w, 2, given);
    sum += blocks(each - 1);
    sum += oldstyle('a', 1.5f);
    return sum + LIMIT + each + weak + tentative[1] + table[1] + renamed + (unknown != 0) == 0;
}
