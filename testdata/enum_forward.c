/* An enum that is referred to before it is defined (GNU C) is complete from
   its definition on, and so is everything that was declared with it before:
   objects, also const and volatile ones, pointers, typedefs and functions. */
int printf(const char *, ...);
enum ie *ep, *ep2;
extern enum ie eo;
extern enum ie eo;
extern const enum ie ceo;
extern volatile enum ie veo;
const enum ie *cep;
enum big fb(enum big);
enum ie fe(void);
void g(enum ie);
const enum ie *fc(const enum ie *);
struct w { enum ie *m; const enum ie *cm; } w;
typedef enum ie T;
typedef const enum ie CT;
extern T et;
extern const T cet;
extern enum big eb;
enum ie { A, B = 5 };
enum big { X = 1, Y = 1L << 40 };
enum ie eo = B, a2[2] = {A, B};
const enum ie ceo = B;
volatile enum ie veo = B;
T et = B;
const T cet = B;
CT cx = B;
enum big eb = Y;
enum ie fe(void) { return B; }
enum big fb(enum big x) { return x + 1; }
int seen;
void g(enum ie x) { seen = x; }
const enum ie *fc(const enum ie *p) { return p + 1; }
void h(void) {
	extern enum neg en;
	const enum neg *p = 0;
	enum neg { M = -1, N = 1L << 40 };
	printf("%d %d\n", (int)sizeof en, (int)sizeof *p);
}
int main(void) {
	ep = a2, ep2 = a2 + 1, w.m = a2 + 1, cep = a2, w.cm = a2;
	printf("%d %d %d %d %d\n", *ep, eo, (int)sizeof eo, (int)(ep2 - ep), ep[1]);
	g(fe());
	printf("%d %d %d %d %d\n", fe(), seen, *w.m, et, (int)sizeof(T));
	printf("%d %d %d %ld %ld\n", (int)sizeof eb, (int)_Alignof(eb), (int)_Alignof(eo), (long)eb, (long)fb(Y));
	printf("%d %d %d %d %d\n", ceo, (int)sizeof ceo, veo, cep[1], (int)sizeof *cep);
	printf("%d %d %d %d %d\n", *fc(cep), w.cm[1], cet, cx, (int)sizeof(CT));
	h();
	return 0;
}
