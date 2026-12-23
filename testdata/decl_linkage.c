/* What a file's symbol table says about its functions and objects. The lists
   in decl_linkage.*.want come from gcc -O0, see TestDeclLinkage. */
inline int plain(int x) { return x + 1; }
extern inline int ext_inline(int x) { return x + 2; }
inline int then_extern(int x) { return x + 3; }
extern int then_extern(int);
int proto_first(int);
inline int proto_first(int x) { return x + 4; }
static inline int stat_inline(int x) { return x + 5; }
static int stat_proto(int);
inline int stat_proto(int x) { return x + 6; }
static int stat_plain(int);
int stat_plain(int x) { return x + 6; }
extern int stat_plain(int);
inline int inline_proto(int);
int inline_proto(int x) { return x + 7; }
inline __attribute__((gnu_inline)) int gnu_plain(int x) { return x + 8; }
extern inline __attribute__((gnu_inline)) int gnu_extern(int x) { return x + 9; }
inline int twice(int);
inline int twice(int x) { return x + 3; }
int in_block(int x) { extern int twice(int); return twice(x); }

int use(int x) {
    return plain(x) + ext_inline(x) + then_extern(x) + proto_first(x) + stat_inline(x) + stat_proto(x) +
           stat_plain(x) + inline_proto(x) + gnu_plain(x) + gnu_extern(x) + twice(x);
}

/* The address of an inline definition is that of the external one. */
int (*const addresses[])(int) = {plain, ext_inline, gnu_extern, twice};

static const int tab[];
static int zero[4];
int get(int i) { return tab[i] + zero[i]; }
static const int tab[] = {5, 6, 7};
static int zero[4] = {1, 2, 3, 4};
static int zero[4];
extern int zero[4];

extern int def;
int def = 3;
extern int def;
extern int weak_def __attribute__((weak));
int weak_def = 3;
extern int late[10];
int late[];
int tent;
int tent;
extern int elsewhere;
int *used(void) { return &elsewhere; }
