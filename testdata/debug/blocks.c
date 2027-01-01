/* What -g notes of a block is no statement of it: the value of a statement
   expression and the warnings are the same with -g. Nothing of a C library is
   used. */
struct pair { long a, b; };
int z = 1;

__attribute__((warn_unused_result)) static int want(void) { return 7; }

static int *local(void)
{
    int l = 1;
    return ({ enum { A }; &l; }); /* a warning */
}

static int runtime(int n)
{
    struct row { int a[n]; } s, t;
    s.a[1] = 3;
    t = ({ s; enum { A }; });
    return t.a[1];
}

int main(void)
{
    int z = 5, bad = 0;
    struct pair p = { 1, 2 };
    bad += ({ 5; enum { B }; }) != 5;
    bad += ({ z; extern int z; }) != 5;
    bad += ({ 2.5; enum { B }; }) != 2.5;
    bad += ({ p; enum { B }; }).b != 2;
    bad += ({ want(); enum { B }; }) != 7;
    ({ enum { C }; want(); }); /* a warning */
    if (z)
        sizeof(enum { D });
    switch (z) {
        enum { E = 5 };
    case E:
        bad += runtime(2) != 3;
        break;
        enum { F };
    default:
        bad++;
    }
    return bad + (local() == &z);
}
