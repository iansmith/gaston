/* A debugger steps through this file (dwarf5_test.go has the lines that it
   stops at). Nothing of a C library is used. */
#include "steps.h"
#define TWICE(x) ((x) \
    + (x))

struct node { int v; struct node *next; };
static struct node nodes[3];
int sum;

static struct node *push(struct node *list, int v)
{
    struct node *n = &nodes[v];
    n->v = v;
    n->next = list;
    return n;
}

static void nothing(void)
{
}

int main(void)
{
    struct node *list = 0;
    int i;
    for (i = 0; i < 3;) {
        list = push(list, i);
        i++; ; int unused;
    }
    while (list) {
        if (list->v == 1)
            sum += 10;
        else
            sum += TWICE(list->v);
        list = list->next;
    }
    nothing();
    switch (sum) {
    case 14:
        sum++;
        break;
    default:
        sum = half(sum);
    }
    return sum == 15 ? 0 : 1;
}
