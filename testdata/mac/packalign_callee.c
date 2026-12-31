#include "packalign.h"

/* What the callee has of a type and of what it was given, in one number. */
#define SEEN(T, sum) (SIZES(T) * 1000000000 + (sum))
#define FOUR(v, p) ((v).c + 3 * (v).x + 5 * (v).y + 7 * (v).e + 11 * (p)->c + 13 * (p)->x + 17 * (p)->y + 19 * (p)->e)

long beyond(struct beyond v, struct beyond *p) { return SEEN(struct beyond, FOUR(v, p)); }
long within(struct within v, struct within *p) { return SEEN(struct within, FOUR(v, p)); }
long mixed(struct mixed v, struct mixed *p)
{
	return SEEN(struct mixed, v.x + 3 * v.y + v.z % 1000 * 5 + 7 * v.a + 11 * v.b + 13 * v.e +
		17 * p->x + 19 * p->y + p->z % 1000 * 23 + 29 * p->a + 31 * p->b + 37 * p->e);
}
long nameless(struct nameless v, struct nameless *p) { return SEEN(struct nameless, v.c + 3 * v.x + 5 * v.e + 7 * p->c + 11 * p->x + 13 * p->e); }
long both(struct both v, struct both *p) { return SEEN(struct both, FOUR(v, p)); }
long beyond2(struct beyond2 v, struct beyond2 *p) { return SEEN(struct beyond2, FOUR(v, p)); }
long within2(struct within2 v, struct within2 *p) { return SEEN(struct within2, FOUR(v, p)); }
long beyond4(struct beyond4 v, struct beyond4 *p) { return SEEN(struct beyond4, FOUR(v, p)); }
long within4(struct within4 v, struct within4 *p) { return SEEN(struct within4, FOUR(v, p)); }
long alone(struct alone v, struct alone *p) { return SEEN(struct alone, FOUR(v, p)); }
