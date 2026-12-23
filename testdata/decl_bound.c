/* The bound of an array may come from another declaration than the initializer. */
int printf(const char *, ...);
extern int a[];
int a[4];
int a[] = {1, 2};
static char s[];
static char s[] = "abc";
int main(void) {
    printf("%d %d %d %d\n", (int)sizeof a, a[1], a[2], a[3]);
    printf("%d %s\n", (int)sizeof s, s);
    return 0;
}
