/* remque — take an element out of a doubly linked list. */

struct link {
    struct link *next, *prev;
};

void remque(void *element) {
    struct link *e = element;
    if (e->next)
        e->next->prev = e->prev;
    if (e->prev)
        e->prev->next = e->next;
}
