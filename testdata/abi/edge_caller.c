/* Objects at both ends of a mapped page: an access wider than the object, on
   either side, faults. */
void putl(long v);
char *guarded(long *size);

#define STRUCT(n) \
	struct c##n { unsigned char b[n]; }; \
	static struct c##n id##n(struct c##n s) { s.b[0]++; return s; } \
	static struct c##n get##n(struct c##n *p) { return *p; } \
	static void try##n(char *at) \
	{ \
		struct c##n *p = (struct c##n *)at, v; int i, sum = 0; \
		*p = (struct c##n){{n}}; v = *p; v.b[n - 1] += 2; *p = v; *p = id##n(*p); v = get##n(p); \
		p->b[n / 2] ^= 0x40; \
		for (i = 0; i < n; i++) sum = sum * 3 + p->b[i] + v.b[i]; putl(sum); \
	}
STRUCT(1) STRUCT(2) STRUCT(3) STRUCT(5) STRUCT(7) STRUCT(8) STRUCT(9) STRUCT(12) STRUCT(13) STRUCT(15)
STRUCT(16) STRUCT(17) STRUCT(23) STRUCT(31) STRUCT(33)

#define SCALAR(T) do { \
	T *p = (T *)(end - sizeof(T)), *q = (T *)start; \
	*p = 5; *p += 2; (*p)++; --*p; *q = *p; *q -= 9; putl((long)*p); putl((long)*q); \
	p = (T *)end; *--p = 3; q[0] = p[0]; putl((long)(p[0] + *q)); } while (0)

struct bits { unsigned a : 3; unsigned b : 7; };
struct __attribute__((packed)) pbits { char c; unsigned a : 3; unsigned b : 10; };
struct tail { long l; char c; };
struct floats { float x, y, z; };

int main(void)
{
	long size;
	char *start = guarded(&size), *end = start + size;
	struct bits *b; struct pbits *pb; struct tail *t; struct floats *f, g;
	char *s;

	if (!start) { putl(-1); return 0; }
#define BOTH(n) try##n(start); try##n(end - n)
	BOTH(1); BOTH(2); BOTH(3); BOTH(5); BOTH(7); BOTH(8); BOTH(9); BOTH(12); BOTH(13); BOTH(15);
	BOTH(16); BOTH(17); BOTH(23); BOTH(31); BOTH(33);
	SCALAR(char); SCALAR(signed char); SCALAR(unsigned char); SCALAR(short); SCALAR(unsigned short);
	SCALAR(int); SCALAR(unsigned); SCALAR(long); SCALAR(float); SCALAR(double); SCALAR(_Bool);
	b = (struct bits *)end - 1; b->a = 6; b->b = 100; b->b++; putl(b->a); putl(b->b);
	pb = (struct pbits *)end - 1; pb->a = 6; pb->b = 1000; pb->b++; putl(pb->a); putl(pb->b); putl(sizeof *pb);
	t = (struct tail *)end - 1; t->c = 1; t->l = 2; *t = (struct tail){3, 4}; putl(t->c + t->l);
	f = (struct floats *)end - 1; f->z = 2.5f; f->x = f->y = 1; g = *f; *f = g; putl(f->z * 2);
	s = end - 4; s[0] = 'a'; s[1] = 'b'; s[2] = 'c'; s[3] = 0; while (*s) putl(*s++);
	return 0;
}
