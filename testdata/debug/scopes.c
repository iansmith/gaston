/* The same names mean different things in different scopes, and a debugger
   stopped in one of them has to say what the program means there. Each call of
   stop is a place where dwarf5_test.go has a debugger stop, by the number in
   it. Nothing of a C library is used. */
struct op *never;            /* not complete in this file */
struct sized { double d; int k; } sized = { 1.5, 2 };
int count = 5;
int item = 6;
int shared = 7;
int total = 8;
int target = 9;
#ifdef __APPLE__ /* has no aliases */
int alias = 9;
#ifndef LAST /* the test may say otherwise */
#define LAST __attribute__((section("__TEXT,__last")))
#endif
#else
extern int alias __attribute__((alias("target")));
#define LAST __attribute__((section(".text.last")))
#endif
enum { LIMIT = 10 };
enum mode { SLOW = 1, FAST };
typedef enum mode small __attribute__((mode(QI)));
typedef enum { NO = 3, YES } reply __attribute__((mode(HI)));
typedef typeof(1) number;
small speed = FAST;
reply answer = YES;
typedef long double pair __attribute__((vector_size(32)));
pair twin = { 1, 2 };
const number constant = 4;
number variable = 5;
volatile int reached;

__attribute__((noinline)) static void stop(int place) { reached = place; }

static int constants(void)
{
    enum { LIMIT = 1, count = 77 };
    int sum = LIMIT + count;
    {
        enum { LIMIT = 2 };
        sum += LIMIT;
        stop(1); /* LIMIT 2, count 77 */
    }
    stop(2); /* LIMIT 1 */
    return sum;
}

static int names(void)
{
    typedef char item;
    item letter = 'q';
    union op { int a; float b; } both = { 3 };
    stop(3); /* item is a type, both a union */
    return letter + both.a;
}

static int tags(void)
{
    struct op { char a; double b; } own = { 'z', 2.5 };
    stop(4); /* own */
    return own.a;
}

static int runtime(int n)
{
    struct sized { int a[n]; int b; } x;
    x.a[0] = 7;
    x.b = 3;
    stop(5); /* x is not a struct sized of the file */
    return x.a[0] + x.b;
}

static int hides(int shared)
{
    {
        extern int shared;
        shared++;
        stop(6); /* shared 8 */
    }
    stop(7); /* shared 20 */
    return shared;
}

static int before(void)
{
    {
        extern int shared;
        stop(16); /* shared 8, not the one that comes */
    }
    int shared = 30;
    return shared;
}

static int constant_hides(void)
{
    enum { shared = 31 };
    {
        extern int shared;
        stop(17); /* shared 8 */
    }
    return shared;
}

/* Blocks beside each other have the type that is declared around them. */
static int shares(int n)
{
    struct part { int of; };
    typedef struct { int of; } bare;
    {
        struct part one = { n };
        bare first = { n };
        n += one.of + first.of;
    }
    {
        struct part two = { n };
        bare second = { n };
        n += two.of + second.of;
    }
    return n;
}

static int nests(n, c, f)
    int n;
    char c;
    float f;
{
    int count = 101;
    static int total = 44;
    int twice(int v)
    {
        stop(8); /* count 101, total 44, c 'c', f 2.5 */
        return 2 * v + count + total + c + f;
    }
    stop(9); /* c 'c', f 2.5 */
    return n ? twice(n) : 0;
}

static int linked(c)
    char c;
{
    int sum = c;
    {
        extern int c;
        stop(10); /* sum */
    }
    stop(11); /* c 'k' */
    return sum + c;
}

/* The nested function is written first. */
LAST static int order(int n)
{
    typedef int row[n];
    row a;
    int in(int b[n][n])
    {
        row *own = &a;
        int deeper(int pad)
        {
            row *far = &a;
            stop(15); /* far points to 3 elements */
            return (*far)[0] + pad;
        }
        stop(14); /* own points to 3 elements */
        return b[1][0] + (*own)[0] + deeper(5);
    }
    int m[n][n];
    a[0] = 1;
    a[1] = 2;
    a[2] = 3;
    m[1][0] = 6;
    stop(12); /* a has 3 elements */
    return in(m);
}

int main(void)
{
    int sum = constants() + names() + tags() + runtime(2) + hides(20) + before() + constant_hides() + shares(1) + nests(3, 'c', 2.5) + linked('k') + order(3);
    stop(13); /* count 5, LIMIT 10, item 6 */
    return sum + alias + speed + answer + constant + variable == 0 || never;
}
int c = 12;
