/* Struct-valued expressions in every position a struct value may appear. */
void putl(long v);
struct P { long a, b, c; };
struct Q { int x, y; };
struct W { int n; struct P p; struct Q q; };

long sum(struct P p) { long r; r = p.a + p.b + p.c; p.a = 0; return r; }
long qsum(struct Q q) { return q.x * 10 + q.y; }
struct P mk(long a) { struct P r; r.a = a; r.b = a + 1; r.c = a + 2; return r; }
struct Q mq(int a) { struct Q r; r.x = a; r.y = a + 1; return r; }
struct P pass(struct P *p) { return *p; }
struct P pick(int c, struct P *p, struct P *q) { return c ? *p : *q; }
struct P chain(long a) { return mk(a + 100); }

struct P garr[3];
struct P g1, g2;

int main(void)
{
	struct P l, m, *p, arr[3];
	struct Q q, qa[3];
	struct W w, *wp;
	struct P i = mk(4);
	struct P j = i;
	struct Q (*fq)(int);
	int n;

	p = &l; wp = &w;
	l.a = 1; l.b = 2; l.c = 3;
	m = *p; putl(m.a + m.c);
	putl(sum(*p)); putl(l.a);
	putl(sum(i)); putl(j.c);
	*p = mk(7); putl(l.b);
	arr[1] = mk(9); putl(arr[1].a);
	putl(sum(arr[1])); putl(arr[1].a);
	garr[2] = arr[1]; putl(garr[2].c);
	g1 = mk(20); g2 = g1; g1 = mk(30); putl(g2.a); putl(g1.a);
	putl(mk(3).b); putl(mq(3).y);
	n = 1;
	m = n ? l : i; putl(m.a);
	m = n - 1 ? l : i; putl(m.a);
	putl(sum(n ? i : l));
	m = (n++, garr[2]); putl(m.a + n);
	m = l = mk(50); putl(m.a + l.c);
	putl(sum(l = i)); putl(l.a);
	putl(sum(pass(p))); putl(sum(pick(0, &i, &g2))); putl(sum(pick(1, &i, &g2)));
	putl(sum(chain(5)));
	w.n = 5; w.p = mk(60); w.q = mq(70); putl(w.n + w.p.b + w.q.y);
	putl(sum(wp->p) + qsum(wp->q));
	wp->p = *p; putl(w.p.a); putl(w.q.x);
	m = wp->p; putl(m.b);
	q = mq(8); qa[0] = q; qa[1] = mq(1); qa[2] = q; putl(qsum(qa[0]) + qsum(qa[1]) + qsum(qa[2]));
	fq = mq; putl(fq(5).x); q = fq(6); putl(qsum(q)); putl(qsum(fq(7)));
	p = arr; *p = mk(80); putl(arr[0].a); putl(p->a);
	putl((*p).b); putl((n ? l : i).b);
	{
		struct W v = { 1, mk(2), mq(3) };
		putl(v.n + v.p.c + v.q.y);
	}
	return 0;
}
