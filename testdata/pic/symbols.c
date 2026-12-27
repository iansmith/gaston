/* Every kind of symbol that code can refer to: by A its address is taken, by C
 * it is called. pic_test.go compares the relocations with those of gcc. */
#define H __attribute__((visibility("hidden")))
#define P __attribute__((visibility("protected")))
#define W __attribute__((weak))

int def;
static int sta;
extern int ext;
H int hdef;
extern H int hext;
P int pdef;
extern P int pext;
W int wdef;
extern W int wext;
W H int whdef;
extern W H int whext;
extern int ali __attribute__((alias("def")));

int fdef(void) { return 1; }
static int fsta(void) { return 2; }
int fext(void);
H int fhdef(void) { return 1; }
H int fhext(void);
P int fpdef(void) { return 3; }
P int fpext(void);
W int fwdef(void) { return 1; }
W int fwext(void);
W H int fwhdef(void) { return 0; }
W H int fwhext(void);

__thread int tdef;
static __thread int tsta;
extern __thread int text;
H __thread int thdef;
extern H __thread int thext;
W __thread int twdef;
extern W __thread int twext;
P __thread int tpdef;

typedef int F(void);
#define A(n) int *a_##n(void) { return &n; }
#define C(n) F *a_##n(void) { return n; } int c_##n(void) { return n(); }
A(def) A(sta) A(ext) A(hdef) A(hext) A(pdef) A(pext) A(wdef) A(wext) A(whdef) A(whext) A(ali)
C(fdef) C(fsta) C(fext) C(fhdef) C(fhext) C(fpdef) C(fpext) C(fwdef) C(fwext) C(fwhdef) C(fwhext)
A(tdef) A(tsta) A(text) A(thdef) A(thext) A(twdef) A(twext) A(tpdef)
