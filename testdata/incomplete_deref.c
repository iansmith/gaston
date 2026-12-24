/* &*p does not access the object p points to, and typeof(*p) only asks for
   its type: both are valid while that type is incomplete (C11 6.5.3.2p3). An
   array of unknown size is used through the pointer to its first element.
   struct inc is completed at the end of the file, after every use; struct
   opaque is never completed. */
int printf(const char *, ...);
struct inc;
union uinc;
extern struct inc obj;
extern union uinc uobj;
extern int arr[];
struct inc *get(void);
int field(struct inc *);

static struct inc *same(struct inc *p) { return &*p; }
static struct inc *twice(struct inc **pp) { return &**pp; }
static struct inc *thrice(struct inc *p) { return &*&*&*p; }
static union uinc *usame(union uinc *u) { return &(*u); }
static struct inc *called(void) { return &*get(); }
static struct inc *cond(struct inc *p, int c) { return c ? &*p : 0; }
static struct inc *omitted(struct inc *p, struct inc *q) { return &*p ?: q; }
static struct inc *cast(void *v) { return &*(struct inc *)v; }
static int isnull(struct inc *p) { return !&*p; }
static struct inc *viatype(struct inc *p) { __typeof__(*p) *q = p; __typeof__(&*p) r = q; return r; }
static __typeof__(*(struct inc *)0) *rettype(struct inc *p) { return p; }
extern __typeof__(*(struct inc *)0) obj;  /* the same object again */
typedef __typeof__(*(struct inc *)0) inc_t;
struct holder { __typeof__(*(struct inc *)0) *m; inc_t *n; };

/* Static initializers: &*&obj is the address of obj. */
struct inc *gp = &*&obj;
int (*garr)[] = &*&arr;
int *gel = &(*&arr)[2];

static int second(int (*pa)[]) { return (*pa)[1]; }
static int first(int (*pa)[]) { return **pa; }
static int *third(int (*pa)[]) { return *pa + 2; }
static int *fourth(int (*pa)[]) { return &(*pa)[3]; }
static int (*whole(int (*pa)[]))[] { return &*pa; }
static int elem(int (*pa)[]) { return (int)sizeof((*pa)[0]) + (int)sizeof(**pa); }
static int sum3(int (*pa)[]) { __typeof__(*pa) *q = pa; __typeof__(**pa) s = 0; for (int i = 0; i < 3; i++) s += (*q)[i]; return s; }
static void store(int (*pa)[], int i, int v) { (*pa)[i] = v; *pa; (void)*pa; }

/* The same where the type stays incomplete. */
struct opaque;
extern struct opaque *handle;
static struct opaque *osame(struct opaque *p) { return &*p; }
static struct opaque *otwice(struct opaque **pp) { return &**pp; }
static struct opaque *ocond(struct opaque *p, int c) { return c ? &*p : &*handle; }
static struct opaque *otype(struct opaque *p) { __typeof__(*p) *q = &*p; return q; }
static int ocount(struct opaque *p) { int n = 0; for (__typeof__(*p) *q = p; &*q != 0 && n < 3; q = 0) n++; return n; }
struct opaque *ghandle = &*(struct opaque *)arr;

struct inc { int a, b; };
union uinc { int i; char c; };
struct inc obj = { 11, 22 };
union uinc uobj = { 33 };
int arr[] = { 1, 2, 3, 4, 5 };
struct inc *get(void) { return &obj; }
struct opaque *handle = (struct opaque *)&obj;
int field(struct inc *p) { return p->b; }

int main(void)
{
	struct inc *p = &obj;
	struct holder h = { p, p };
	printf("%d %d %d %d %d\n", same(p) == p, twice(&p) == p, thrice(p) == p, usame(&uobj) == &uobj, called() == p);
	printf("%d %d %d %d %d\n", cond(p, 1) == p, cond(p, 0) == 0, omitted(p, 0) == p, omitted(0, p) == p, cast(p) == p);
	printf("%d %d %d %d %d\n", isnull(p), isnull(0), viatype(p) == p, rettype(p) == p, field(h.m) + h.n->a);
	printf("%d %d %d\n", gp == p, garr == &arr, *gel);
	printf("%d %d %d %d %d %d %d\n", second(&arr), first(&arr), *third(&arr), *fourth(&arr), whole(&arr) == &arr,
		elem(&arr), sum3(&arr));
	store(&arr, 4, 50);
	printf("%d\n", arr[4]);
	printf("%d %d %d %d %d %d %d\n", osame(handle) == handle, otwice(&handle) == handle, ocond(0, 0) == handle,
		ocond(0, 1) == 0, otype(handle) == handle, ocount(handle), ghandle == (struct opaque *)arr);
	return 0;
}
