int printf(const char *, ...);
static int v[] = {__builtin_strcmp("a", "z"), __builtin_strcmp("z", "a"), __builtin_strcmp("a", "a"), __builtin_strcmp("\200", "a"),
  __builtin_strcmp("abc", "ab"), __builtin_strncmp("abz", "abc", 2), __builtin_strncmp("abz", "abc", 3) > 0, __builtin_strncmp("a", "b", 0),
  __builtin_strncmp("ab\0x", "ab\0y", 4), __builtin_memcmp("ab\0x", "ab\0y", 4), __builtin_memcmp("a", "\377", 1), __builtin_memcmp("a", "b", 0)};
static unsigned long n[] = {__builtin_strlen("a\0b"), __builtin_strlen("abc" + 1), __builtin_strspn("aabc", "ab"), __builtin_strcspn("aabc", "xc"), __builtin_strspn("aa", "a"), __builtin_strcspn("aa", "")};
static char *p[] = {__builtin_strchr("abcabc", 'b'), __builtin_strrchr("abcabc", 'b'), __builtin_strstr("abcabc", "ca"), __builtin_strpbrk("abcabc", "xc"), __builtin_strchr("ab", 'x'), __builtin_index("hello", 'l'), __builtin_rindex("hello", 'l'), __builtin_strchr("ab", 0), __builtin_strstr("ab", ""), __builtin_strchr("ab", 'b' + 256)};
static char *m = __builtin_memchr("a\0bc", 'b', 4);
static const char name[8] = "gaston";
static int k = __builtin_strlen(name) * 10 + __builtin_strlen(name + 2);
int size[__builtin_strlen("four")];
int main(void) {
    for (int i = 0; i < sizeof v / sizeof *v; i++) printf("%d ", v[i]);
    for (int i = 0; i < sizeof n / sizeof *n; i++) printf("%lu ", n[i]);
    for (int i = 0; i < sizeof p / sizeof *p; i++) printf("[%s] ", p[i] ? p[i] : "null");
    printf("[%s] %d %zu\n", m, k, sizeof size);
    switch (3) { case __builtin_strlen("abc"): printf("three\n"); }
    return 0;
}
