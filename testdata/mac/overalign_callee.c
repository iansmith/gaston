#include "overalign.h"

/* What the callee has of a type and of what it was given, in one number. */
#define SEEN(T, sum) (SIZES(T) * 1000000000 + (sum))

long stays(struct stays v, struct stays *p) { return SEEN(struct stays, v.c + 3 * v.x + 5 * v.d + 7 * p->c + 11 * p->x + 13 * p->d); }
long moves(struct moves v, struct moves *p) { return SEEN(struct moves, v.c + 3 * v.x + 5 * v.d + 7 * p->c + 11 * p->x + 13 * p->d); }
long run(struct run v, struct run *p)
{
	return SEEN(struct run, v.c + 3 * v.x + 5 * v.y + 7 * v.z + 11 * v.d + 13 * p->c + 17 * p->x + 19 * p->y + 23 * p->z + 29 * p->d);
}
long after(struct after v, struct after *p)
{
	return SEEN(struct after, v.c % 1000 + 3 * v.x + 5 * v.y + 7 * v.d + p->c % 1000 * 11 + 13 * p->x + 17 * p->y + 19 * p->d);
}
long narrow(struct narrow v, struct narrow *p)
{
	return SEEN(struct narrow, v.c[2] + 3 * v.x + 5 * v.y + 7 * v.d + 11 * p->c[1] + 13 * p->x + 17 * p->y + 19 * p->d);
}
long far(struct far v, struct far *p) { return SEEN(struct far, v.c[0] + 3 * v.x + 5 * v.y + 7 * v.d + 11 * p->c[0] + 13 * p->x + 17 * p->y + 19 * p->d); }
long ownalign(struct ownalign v, struct ownalign *p) { return SEEN(struct ownalign, v.c + 3 * v.x + 5 * v.d + 7 * p->c + 11 * p->x + 13 * p->d); }
long crossing(struct crossing v, struct crossing *p)
{
	p->x += v.x;
	return SEEN(struct crossing, v.c + 3 * v.x + 5 * v.d + 7 * p->c + 11 * p->x + 13 * p->d);
}
long both(union both v, union both *p) { return SEEN(union both, v.c + 3 * p->c); }
