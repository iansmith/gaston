#include "msstruct.h"

/* What the callee has of a type and of what it was given, in one number. */
#define SEEN(T, sum) (SIZES(T) * 1000000000 + (sum))

long ticket(struct ticket v, struct ticket *p)
{
	return SEEN(struct ticket, v.x + 3 * v.y + 5 * v.z + 7 * v.a + 11 * v.b
		+ 13 * p->x + 17 * p->y + 19 * p->z + 23 * p->a + 29 * p->b);
}
long mixed(struct mixed v, struct mixed *p)
{
	return SEEN(struct mixed, v.a + 3 * v.b + 5 * v.c + 7 * v.d + 11 * p->a + 13 * p->b + 17 * p->c + 19 * p->d);
}
long zero(struct zero v, struct zero *p) { return SEEN(struct zero, v.c + 3 * v.d + 5 * p->c + 7 * p->d); }
long after(struct after v, struct after *p) { return SEEN(struct after, v.c + 3 * v.d + 5 * p->c + 7 * p->d); }
long unnamed(struct unnamed v, struct unnamed *p) { return SEEN(struct unnamed, v.c + 3 * v.d + 5 * p->c + 7 * p->d); }
long attr(struct attr v, struct attr *p)
{
	return SEEN(struct attr, v.a + 3 * v.b + 5 * v.c + 7 * v.d + 11 * p->a + 13 * p->b + 17 * p->c + 19 * p->d);
}
long either(union either v, union either *p) { return SEEN(union either, v.a + 3 * p->a + 5 * v.b); }
long bits(union bits v, union bits *p) { return SEEN(union bits, v.a + 3 * p->a); }
long packed1(struct packed1 v, struct packed1 *p)
{
	return SEEN(struct packed1, v.c + 3 * v.x + 5 * v.d + 7 * v.e + 11 * p->c + 13 * p->x + 17 * p->d + 19 * p->e);
}
long plain(struct plain v, struct plain *p)
{
	return SEEN(struct plain, v.x + 3 * v.y + 5 * v.z + 7 * v.a + 11 * v.b
		+ 13 * p->x + 17 * p->y + 19 * p->z + 23 * p->a + 29 * p->b);
}
