// Several declarators in one member declaration, in every combination, and
// types defined inside a member declaration.
int printf(const char *, ...);
void *memset(void *, int, unsigned long);
void *malloc(unsigned long);

#define OFF(T, m) ((int)((char *)&((T *)0)->m - (char *)0))

struct key { char name[25], alg[11]; unsigned char *data; int len; };

struct mixed {
	void *opaque, *padding[4];
	unsigned long count;
	char tail, *end, **ends, last;
	int a, b[3], *c, (*op)(int, int), d;
	short s : 3, : 2, t : 5, u;
	const char *const *names, *title;
};

union addr { struct { unsigned char b[4]; } v4; long align; };
struct iface { struct iface *next, *hash; union addr addr, mask, ifu; unsigned index; };

struct when { struct { long sec; unsigned nsec; int pad; } atime, btime, *last; int n; };

struct loadseg { unsigned long addr, vaddr, size; };
struct loadmap { unsigned short version, nsegs; struct loadseg segs[]; };
struct file { long f; unsigned char buf[8 + 16], rest[]; };

struct state {
	int version;
	enum { CONSISTENT, ADD = 5, DELETE } state;
	enum tagged { LOW = -3, NEXT } level, *where;
	unsigned long base;
};

struct outer {
	struct inner { int x, y; } in, *pin;
	struct { int u; union { int p; char q; }; };
	union { long l; char bytes[8]; } un[2];
	char *(*lookup)(const char *, int), *(*table[2])(void);
};

static int add(int a, int b) { return a + b; }
static char *one(void) { return "one"; }
static char *two(void) { return "two"; }
static char *skip(const char *s, int n) { return (char *)s + n; }

int main(void) {
	printf("key %d %d %d %d %d\n", (int)sizeof(struct key), OFF(struct key, name), OFF(struct key, alg),
		OFF(struct key, data), OFF(struct key, len));
	printf("mixed %d %d %d %d %d %d %d\n", OFF(struct mixed, padding), OFF(struct mixed, count),
		OFF(struct mixed, tail), OFF(struct mixed, end), OFF(struct mixed, ends), OFF(struct mixed, last), OFF(struct mixed, a));
	printf("mixed %d %d %d %d\n", OFF(struct mixed, b), OFF(struct mixed, c), OFF(struct mixed, op), OFF(struct mixed, d));

	const char *list[] = {"x", "yy"};
	struct mixed m;
	memset(&m, 0, sizeof m);
	m.a = 1; m.b[0] = 2; m.b[1] = 3; m.b[2] = 4; m.d = 5;
	m.c = &m.b[1];
	m.op = add;
	m.s = 2; m.t = 9; m.u = 1234;
	m.names = list; m.title = list[1];
	m.padding[3] = &m; m.end = "end"; m.ends = &m.end;
	printf("%d %d %d\n", m.op(m.a, m.d), *m.c, m.d);
	printf("%d %d %d %s %s %d %s\n", m.s, m.t, m.u, m.names[1], m.title, m.padding[3] == (void *)&m, *m.ends);

	printf("iface %d %d %d %d\n", (int)sizeof(struct iface), OFF(struct iface, mask), OFF(struct iface, ifu), OFF(struct iface, index));
	struct iface i;
	i.addr.align = 7; i.mask.align = -1; i.ifu.align = 9; i.next = i.hash = &i;
	printf("%ld %ld %ld %d\n", i.addr.align, i.next->mask.align, i.hash->ifu.align, i.next == i.hash);

	struct when w;
	w.atime.sec = 10; w.btime.nsec = 11; w.last = &w.btime; w.last->pad = 12; w.n = 13;
	printf("when %d %d: %ld %d %d %d\n", OFF(struct when, btime), OFF(struct when, n), w.atime.sec, w.btime.nsec, w.btime.pad, w.n);

	printf("flex %d %d %d\n", OFF(struct loadmap, nsegs), OFF(struct loadmap, segs), OFF(struct file, rest));
	struct file *f = malloc(sizeof *f + 4);
	f->rest[3] = 77; f->buf[23] = 66;
	printf("%d %d\n", f->rest[3], f->buf[23]);

	struct state st = {1, DELETE, NEXT, 0, 99};
	st.where = &st.level;
	printf("state %d: %d %d %d %lu %d\n", (int)sizeof(struct state), st.state, st.level, *st.where, st.base, ADD);

	struct outer o;
	struct inner in = {3, 4};
	o.in = in; o.pin = &o.in; o.u = 5; o.p = 6;
	o.un[1].l = 8;
	o.lookup = skip; o.table[0] = one; o.table[1] = two;
	printf("outer %d %d %d %d %ld %s %s %s\n", o.in.x, o.pin->y, o.u, o.q, o.un[1].l, o.lookup("skipped", 4), o.table[0](), o.table[1]());
	return 0;
}
