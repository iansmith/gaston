/* Structs laid out under #pragma pack, shared by the two files. */
#pragma pack(push, 1)
struct p9 { char tag; double d; };                    /* 9 bytes: two integer registers */
struct p17 { char tag; long a; long b; };             /* 17 bytes: by reference */
struct pf { float x, y; };                            /* still two floats */
struct pbits { char c; int low : 3; int mid : 30; unsigned long wide : 40; char end; };
struct pnest { char c; struct p9 in; short s; };
#pragma pack(2)
struct p2 { char c; int i; char d; long l; };         /* 16 bytes, members at 2, 6 and 8 */
#pragma pack(pop)
#pragma pack(4)
struct p4 { char c; double d; long double q; int i __attribute__((aligned(8))); };
union u4 { char c; long l; double d; };
#pragma pack()
struct plain { char c; struct p9 a; struct p2 b; long l; };

extern struct p9 g9[3];
extern struct pbits gbits;
extern struct plain gplain;

struct p9 twice9(struct p9 v);
struct p17 swap17(struct p17 v);
struct pf turnf(struct pf v);
struct pbits rebits(struct pbits v);
struct pnest renest(struct pnest v, struct p9 in);
struct p2 add2(struct p2 a, struct p2 b);
struct p4 fill4(char c, double d, int i);   /* q stays 0: gaston's long double is not gcc's */
union u4 pick4(union u4 u, int which);
long walk9(struct p9 *p, int n);
double *field9(struct p9 *p);
long *field2(struct p2 *p);
long many(char c, struct p9 a, char d, struct p2 b, struct p17 e, struct pf f, struct p9 g, struct p2 h);
long sizes(void);
long globals(void);
