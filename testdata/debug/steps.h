static inline int half(int x)
{
    return x
        / 2;
}

inline int find(struct node *n, int v)
{
    while (n) {
        if (n->v == v)
            return 1;
        n = n->next;
    }
    return 0;
}
