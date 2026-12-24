enum e { A = 0, B = 200 }; enum n { M = -1, N = 3 }; enum big { X = 1ul << 40 };
enum one { O }; enum __attribute__((packed)) pk { Q = 255 }; enum mn { MM = -8 };
struct s { enum e a : 7; enum e b : 8; enum e : 3; enum n c : 2; enum n d : 3; enum big f : 40; enum big g : 41; enum one h : 1; enum pk i : 7; enum pk j : 8; };
union u { enum e a : 1; const enum n b : 1; enum mn c : 3; enum mn d : 4; }; typedef enum e T; struct t { T x : 5, y : 9; __typeof__((enum e)0) z : 4; };
void f(void) { struct q { enum e a : 2; }; } int g(struct { enum e a : 2; } *p);
enum later; struct p { enum later *q; }; enum later { L = 9 }; struct r { enum later q : 3; int k : 3; unsigned w : 1; _Bool b : 1; };
enum z { Z = 0 }; struct z1 { enum z a : 1; }; enum neg0 { NN = -1 }; struct z2 { enum neg0 a : 1; };
enum ul { UL = 18446744073709551615ul }; struct z3 { enum ul a : 63; enum ul b : 64; };
enum m { MA = 3 } __attribute__((mode(QI))); struct z4 { enum m a : 1; enum m b : 2; };
void bl(void) { enum e { A = 3 }; struct q { enum e a : 2; enum e b : 1; }; { enum e; } } struct z5 { enum e a : 7; };
struct z6 { enum e : 0; const volatile enum e y : 1; enum { I = 5 } in : 2, in2 : 3; };
struct z7 { enum
 e : 2; enum e
 k
 : 2,
 : 0; };
#define W enum e w : 3
struct z8 { W; };
