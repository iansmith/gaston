extern int before_decl;          /* declared before, defined in region */
void before_fn(void);
int attr_before __attribute__((visibility("protected")));
#pragma GCC visibility push(hidden)
int tent;                        /* tentative */
int init = 1;
void fn(void) { }
extern int ext_used;             /* undefined, used */
extern int ext_unused;
void ext_fn(void);
static int stat_v = 2;
static void stat_fn(void) { }
int before_decl = 3;
void before_fn(void) { }
int attr_before = 4;
int attr_in __attribute__((visibility("default"))) = 5;
void attr_fn(void) __attribute__((visibility("protected")));
void attr_fn(void) { }
extern int in_then_out;
void in_then_out_fn(void);
_Thread_local int tls_v = 6;
int weak_v __attribute__((weak)) = 7;
extern int alias_v __attribute__((alias("init")));
void blk(void) { extern int blk_ext; blk_ext = ext_used; ext_fn(); stat_fn(); stat_v++; }
#pragma GCC visibility push(protected)
int nested = 8;
extern int redecl;               /* protected here */
#pragma GCC visibility push(default)
int nested_default = 9;
#pragma GCC visibility pop
int nested_back = 10;
#pragma GCC visibility pop
int hidden_again = 11;
extern int redecl;               /* hidden region now */
#pragma GCC visibility pop
int after = 12;
int in_then_out = 13;
void in_then_out_fn(void) { }
int redecl = 14;
extern int after_used;
int use(void) { return after_used + ext_used; }
#pragma GCC visibility pop
