#include "nameless.h"

/* What the callee has of a type and of two members, in one number. */
#define SEEN(T, a, b) ((SIZES(T) * 100 + (a)) * 100 + (b))

long zero(struct zero v, struct zero *p) { return SEEN(struct zero, v.d, p->d) + v.c * 7 + p->c; }
long gap(struct gap v, struct gap *p) { return SEEN(struct gap, v.d, p->d) + v.c * 7 + p->c; }
long wide(struct wide v, struct wide *p) { return SEEN(struct wide, v.d, p->d) + v.c * 7 + p->c; }
long two(struct two v, struct two *p) { return SEEN(struct two, v.d, p->d) + v.s * 7 + p->c; }
long inside(struct inside v, struct inside *p) { return SEEN(struct inside, v.d, p->d) + v.in.c * 7 + p->in.c; }
long packed(struct packed v, struct packed *p) { return SEEN(struct packed, v.z, p->b) + v.y * 7 + p->a + p->x; }
long own(struct own v, struct own *p) { return SEEN(struct own, v.d, p->d) + v.c * 7 + p->c; }
long ownbits(struct ownbits v, struct ownbits *p) { return SEEN(struct ownbits, v.d, p->d) + v.c * 7 + p->c; }
long either(union either v, union either *p) { return SEEN(union either, v.c, p->c); }
long limited(struct limited v, struct limited *p) { return SEEN(struct limited, v.x, p->x) + v.c * 7 + p->c; }
long named(struct named v, struct named *p) { return SEEN(struct named, v.d, p->d) + v.x * 7 + p->x; }
