/* -Wenum-int-mismatch, which -Wall has: a declaration whose type has an
   enumerated type where an earlier declaration of the same object or
   function has the integer type that the enumeration is compatible with, or
   the other way round. gcc 13 names the type of the later declaration. Every
   line here has the warnings of gcc 13 -Wall, or none: see
   TestEnumIntMismatchWarning. */
enum e { A, B };
enum n { N = -1, P = 1 };
enum b { BIG = 0x100000000 };
enum e x1; unsigned x1;
unsigned x2; enum e x2;
extern enum e x3; extern unsigned x3;
extern enum n x4; extern int x4;
extern int x5; extern enum n x5;
extern enum b x6; extern unsigned long x6;
extern enum e x7; extern enum e x7;
extern enum e *x9; extern unsigned *x9;
extern enum e x10[3]; extern unsigned x10[3];
extern enum e x11[]; extern unsigned x11[4];
extern enum e (*x13)(void); extern unsigned (*x13)(void);
extern void (*x14)(enum e); extern void (*x14)(unsigned);
extern enum e **x15; extern unsigned **x15;
enum e f1(void); unsigned f1(void);
unsigned f2(void); enum e f2(void);
void f3(enum e); void f3(unsigned);
void f4(enum e *); void f4(unsigned *);
void f5(int, enum n); void f5(int, int);
enum e f6(void); unsigned f6(void) { return 0; }
unsigned f7(enum e x); unsigned f7(unsigned x) { return x; }
void f8(enum e (*)(void)); void f8(unsigned (*)(void));
void f9(enum e, ...); void f9(unsigned, ...);
void f10(); void f10(enum e x) { (void)x; }
enum e f11(); unsigned f11(void);
void f12(enum e a[2]); void f12(unsigned a[2]);
struct s { enum e m; }; 
void f13(void) { extern enum e x16; extern unsigned x16; (void)x16; }
extern enum e x17; void f14(void) { extern unsigned x17; (void)x17; }
static enum e x18; static unsigned x18;
enum e x19 = A; extern unsigned x19;
extern unsigned x20; enum e x20 = B;
void f16(unsigned); void f16(a) enum e a; { }
extern enum e x21; extern unsigned x21; extern unsigned x21; extern enum e x21;
enum fwd f17(void);
unsigned f20(void); enum e f20();
enum e f21(); unsigned f21();
enum e f22(void); unsigned f22() { return 0; }
enum e f23(); unsigned f23(void) { return 0; }
unsigned f24(void) { return 0; } enum e f24();
unsigned f25() { return 0; } enum e f25();
void f26(enum e); void f26(a) unsigned a; { }
extern unsigned x22[]; enum e x22[3] = { A };
unsigned x23; enum e x23; unsigned x23; unsigned x23;
static unsigned f27(void); static enum e f27(void) { return A; }
void f28(void) { enum e x24(void); unsigned x24(void); }
enum e x25(void); void f29(void) { unsigned x25(void); }
typedef unsigned U; U x26; enum e x26;
enum e x27; __typeof__(x27) x27; unsigned x27;
unsigned long x28; enum b x28;
enum e *f30(void); unsigned *f30(void);
int f31(enum n); int f31(int);
enum e f32(enum e); unsigned f32(unsigned);
enum e x29; enum e x29; unsigned x30; unsigned x30;
void f33(enum e, enum n); void f33(enum e, enum n);
int f34(void); unsigned x31; long x32; enum n *x33; enum n *x33;
void f35(void (*)(enum e), unsigned (*)[3]); void f35(void (*)(unsigned), enum e (*)[3]);
struct t { enum e m; unsigned u; }; extern struct t x34; extern struct t x34;
unsigned use(void) { return x18 + f27(); }
