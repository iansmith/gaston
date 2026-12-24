int printf(const char *, ...);
struct point { int x, y; struct { short lo, hi; } in; float f; unsigned bits : 5; int a[3]; };
union num { int i; double d; };
constexpr int three = 3;
constexpr unsigned char top = 255;
constexpr long big = 1L << 40;
constexpr double half = 0.5;
constexpr float nan_ = __builtin_nanf("");
constexpr struct point p = {1, .in = {7}, .f = 2.5f, .bits = 17, .a = {4, 5}};
constexpr struct point copy = p;
constexpr union num n = {.d = 1.5};
constexpr int table[] = {three, three * 2, [5] = three << 2};
constexpr char text[] = "abc";
constexpr int *null = nullptr;
int sized[three + p.in.lo];
struct field { unsigned b : three; };
enum { E = p.bits, Zero = p.y };
static int from[] = {table[1], p.a[1], (int)p.f};
static const int *addr = &table[2];
int *zero = (int *)(three - 3);

static int kind(int c) {
    switch (c) {
    case three: return 1;
    case p.in.lo: return 2;
    case (constexpr int){9}: return 3;
    }
    return 0;
}
static int jump(int c) {
    if (c)
        goto in;
    c = 100;
    {
        constexpr int k = 42;
        constexpr struct point q = {8, 9};
    in:
        return c + k + q.y;
    }
}
static int *counter(void) { return &(static int){10}; }
static int *slots(int i) { return &(static int[3]){1, 2, 3}[i]; }
static struct point *where(void) { return &(static struct point){.x = 5}; }
static int thread(void) { return ++(static _Thread_local int){20}; }
static int fresh(void) { return ++(register int){30}; }
static int literal(int i) { return (constexpr int[]){6, 7, 8}[i] + ((constexpr struct point){1, 2}).y; }
static int total(int n) {
    constexpr int step = 4;
    int sum = 0, room[step];
    for (constexpr int first = 2; n > 0; n--)
        sum += (room[n % step] = first * step);
    { constexpr int step = 1; sum += step; }
    static constexpr long limits[] = {step, step * step};
    constexpr auto inferred = 1.25;
    return sum + limits[1] + sizeof room + (int)(inferred * 4);
}
int main(void) {
    printf("%d %d %ld %g %d\n", three, top, big, half, nan_ != nan_);
    printf("%d %d %d %d %g %d %d %d\n", p.x, p.y, p.in.lo, p.in.hi, p.f, p.bits, p.a[1], p.a[2]);
    printf("%d %g %d %g\n", copy.in.lo, copy.f, copy.a[0], n.d);
    printf("%d %d %d %zu %s %d\n", table[0], table[1], table[5], sizeof table, text, null == 0);
    printf("%zu %d %d %d %d %d %d\n", sizeof sized, E, Zero, from[0], from[1], from[2], zero == 0);
    printf("%d %d %d %d %d\n", kind(3), kind(7), kind(9), kind(1), addr[3]);
    printf("%d %d\n", jump(0), jump(1));
    ++*counter(); ++*counter(); ++*slots(1); where()->y += 3; where()->y += 3;
    printf("%d %d %d %d\n", *counter(), *slots(1), where()->x, where()->y);
    thread(); fresh();
    printf("%d %d %d %d\n", thread(), fresh(), literal(2), total(3));
    printf("%d %d\n", _Generic(three, int: 1, default: 0), _Generic(&three, const int *: 1, default: 0));
    return 0;
}
