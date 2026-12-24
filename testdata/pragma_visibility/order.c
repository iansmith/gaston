void def_before(void) { }
int obj_before = 1;
int tent_before;
#pragma GCC visibility push(hidden)
extern int prag_then_attr;
void prag_then_attr_fn(void);
void def_before(void);
extern int obj_before;
extern int tent_before;
struct s { int m; };
typedef int T;
enum e { E1 };
void params(int p) { int local = p; (void)local; { extern void inner_fn(void); inner_fn(); } }
static int st; int *use_st(void) { return &st; }
extern int only_declared;
struct big { char c[200]; }; void memuser(struct big *a, struct big *b) { *a = *b; }
int __attribute__((visibility("hidden"))) same = 1;
int __attribute__((visibility("internal"))) intern = 1;
#pragma GCC visibility pop
int prag_then_attr __attribute__((visibility("default"))) = 2;
void prag_then_attr_fn(void) __attribute__((visibility("protected")));
void prag_then_attr_fn(void) { }
void f2(void);
#pragma GCC visibility push(internal)
void f2(void) { }
int iv;
#pragma GCC visibility pop
_Pragma("GCC visibility push(protected)") int op1 = 1; _Pragma("GCC visibility pop") int op2 = 2;
void infn(void) {
#pragma GCC visibility push(hidden)
	extern int infn_ext; infn_ext = 1;
#pragma GCC visibility pop
	extern int infn_ext2; infn_ext2 = 1;
}
#pragma GCC visibility push(hidden)
int unclosed = 1;
