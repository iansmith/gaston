/* The ";" of a member declaration was a separator to some old compilers, and
   the last member of a struct or union went without one. gcc accepts that
   with a warning ("no semicolon at end of struct or union"). */
#include <stdio.h>

struct point { int x; int y };
union word { unsigned u; unsigned char c[4] };
struct flags { unsigned ro : 1, hidden : 1; unsigned level : 4 };
struct line { struct point from, to; struct { int width } pen } l = { { 1, 2 }, { 3, 4 }, { 5 } };
typedef struct { char *name; struct point at } place;

#define PAIR(t) struct { t first; t second }

static int span(p)
struct line *p;
{
	struct delta { int dx, dy } d;

	d.dx = p->to.x - p->from.x;
	d.dy = p->to.y - p->from.y;
	return d.dx * d.dx + d.dy * d.dy;
}

int main(void)
{
	union word w;
	struct flags f = { 1, 0, 9 };
	place here = { "here", { 7, 8 } };
	PAIR(long) pr = { 10, 20 };

	w.u = 0x01020304;
	printf("%d %d %d\n", (int)sizeof(struct point), (int)sizeof(union word), (int)sizeof(struct line));
	printf("%d %d\n", w.c[0] + w.c[3], span(&l) + l.pen.width);
	printf("%d %d %d\n", f.ro, f.hidden, f.level);
	printf("%s %d %d %ld\n", here.name, here.at.x, here.at.y, pr.first + pr.second);
	return (int)sizeof(struct { char c[3]; char d }) - 4;
}
