struct f2 { float x, y; };
struct nest4 { struct f2 p; float q; };          /* 12 bytes, 4-byte aligned */
struct s12 { int a, b, c; };
struct s3 { char a[3]; };
struct flags { _Bool on; signed char level; short rest; };

struct nest4 turn(struct nest4 s);
float weigh(struct nest4 s, struct nest4 t, struct nest4 u);
struct nest4 *next4(struct nest4 *p);
long sum4(struct nest4 *p, int n);
struct s12 *skip12(struct s12 *p, long n);
long sum12(struct s12 *p, struct s12 *end);
int sum3(struct s3 *p, int n);
void scale(float *p, int n, float by);
int tally(int *p, int *end);
short widest(short *p, int n);
struct flags flip(struct flags f);
_Bool both(_Bool a, _Bool b);
_Bool nonzero(int v);
_Bool *mark(_Bool *p, int v);
signed char low(int v);
unsigned char ulow(int v);
short half(int v);
int neg(int v);
unsigned uneg(int v);
