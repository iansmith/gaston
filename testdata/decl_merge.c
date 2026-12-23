/* Several file-scope declarations of one object make one object. */
int printf(const char *, ...);

static const int tab[];
static int n[4];
static int m;
int get(int i) { return tab[i] + n[i] + m; }
int *pm(void) { return &m; }
static const int tab[] = {5, 6, 7};
static int n[4] = {1, 2, 3, 4};
static int m = 9;
static int m;
int get2(int i) { return tab[i] + n[i] + m; }

int late[];
extern int late[10];
int *last(void) { return &late[9]; }
int after = 77;

int common;
extern int common;
int common = 4;
int common;
extern int common;

static int hidden_obj;
extern int hidden_obj;
int *ph(void) { return &hidden_obj; }

extern int al;
int al __attribute__((aligned(64)));
int al;

int blocks(int w) {
    if (w) { static int s = 1; return s++; }
    else { static int s = 100; return s++; }
}

int main(void) {
    m = 10;
    printf("%d %d %d\n", get(1), get2(1), pm() == &m);
    printf("%d %d\n", (int)sizeof late, (int)(last() - late));
    *last() = 5;
    printf("%d %d\n", late[9], after);
    printf("%d\n", common);
    hidden_obj = 3;
    printf("%d\n", *ph());
    printf("%d\n", (int)((unsigned long)&al % 64));
    blocks(1); blocks(0);
    printf("%d %d\n", blocks(1), blocks(0));
    return 0;
}
