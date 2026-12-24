#define W __attribute__((warn_unused_result))
int a(void); void ta(void){ a(); } int a(void) W; void tb(void){ a(); } int a(void); void tc(void){ a(); }
int b(void) W; void td(void){ int b(void); b(); }
void te(void){ extern int c(void) W; c(); } int c(void); void tf(void){ c(); }
int (*fp)(void) W; void tg(void){ fp(); (*fp)(); }
typedef int F(void) W; F tyf; void th(void){ tyf(); }
typedef int (*PF)(void) W; PF pf; void ti(void){ pf(); }
struct s { int (*m)(void) W; } s; void tj(void){ s.m(); }
void tk(int (*p)(void) W){ p(); }
[[nodiscard]] int n1(void); void tl(void){ (*n1)(); (&n1)(); int (*q)(void)=n1; q(); }
int n2(void); void tm(void){ n2(); } [[nodiscard("late")]] int n2(void); void tn(void){ n2(); } [[nodiscard]] int n2(void); void to(void){ n2(); }
typedef struct [[nodiscard("why")]] { int a; } anon; anon an(void); void tp(void){ an(); anon (*q)(void)=an; q(); (*an)();}
struct [[nodiscard]] f; struct f { int a; }; struct f ff(void); void tq(void){ ff(); }
struct g { int a; }; struct [[nodiscard]] g; struct g gg(void); void tr(void){ gg(); }
const struct f cf(void); void ts(void){ cf(); }
union [[nodiscard]] u {int a;}; union u uu(void); void tt(void){ uu(); }
[[nodiscard]] [[gnu::warn_unused_result]] int both(void); void tu(void){ both(); }
W W int dup(void) W; void tv(void){ dup(); }
static int st(void) W; static int st(void){return 1;} void tw(void){ st(); }
int W defd(void){return 1;} void tx(void){ defd(); }
static inline W int inl(void){return 1;} void ty(void){ inl(); }
__typeof__(b) b2; void tz(void){ b2(); }
[[nodiscard]] double dd(void); void t1(void){ dd(); (float)dd(); (double)dd(); }
[[nodiscard]] char ch(void); void t2(void){ ch(); (int)ch(); (char)ch(); (unsigned char)ch(); (signed char)ch(); (short)ch();}
[[nodiscard]] int *pp(void); void t3(void){ pp(); (void*)pp(); (char*)pp(); (long)pp(); *pp(); pp()[1];}
