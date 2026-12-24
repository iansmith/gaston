/* insque — put an element of a doubly linked list after another, as musl's. */

struct link {
    struct link *next, *prev;
};

void insque(void *element, void *after) {
    struct link *e = element, *p = after;
    if (!p) {
        e->next = e->prev = 0;
        return;
    }
    e->next = p->next;
    e->prev = p;
    p->next = e;
    if (e->next)
        e->next->prev = e;
}
