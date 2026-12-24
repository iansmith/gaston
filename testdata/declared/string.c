#define _GNU_SOURCE
#include <string.h>
#include <locale.h>
#include <stdlib.h>
#include <stdio.h>
int main(void) {
    char b[32], *e;
    e = stpcpy(b, "abc");
    printf("%s %d\n", b, (int)(e - b));
    e = stpncpy(b, "de", 5);
    printf("%s %d\n", b, (int)(e - b));
    char *d = strdup("dup"), *n = strndup("ndup", 2);
    printf("%s %s\n", d, n);
    free(d);
    free(n);
    locale_t c = newlocale(LC_ALL_MASK, "C", (locale_t)0);
    printf("%d %d %d\n", strcoll_l("a", "b", c) < 0, (int)strxfrm_l(b, "xy", sizeof b, c), strerror_l(2, c)[0] != 0);
    printf("%d\n", strsignal(2)[0] != 0);
    const char *h = "Hay Needle hay";
    printf("%s|%s\n", (char *)memmem(h, strlen(h), "Need", 4), strcasestr(h, "NEEDLE"));
    memset(b, 0, sizeof b);
    char *after = memccpy(b, "stop:here", ':', 9);
    printf("%s %d\n", b, (int)(after - b));
    char list[] = "a,,b", *p = list, *tok;
    while ((tok = strsep(&p, ",")) != NULL) printf("[%s]", tok);
    printf("\n");
    strcpy(b, "12");
    size_t l1 = strlcpy(b, "123456", 4);
    size_t l2 = strlcat(b, "xyz", 6);
    printf("%s %d %d\n", b, (int)l1, (int)l2);
    explicit_bzero(b, 3);
    printf("%d %d\n", b[0], b[2]);
    const char *z = "abc";
    printf("%d %d\n", strverscmp("a9", "a10") < 0, (int)(strchrnul(z, 'q') - z));
    const char *r = "abcabc";
    printf("%d\n", (int)((const char *)memrchr(r, 'b', 6) - r));
    printf("%d\n", (int)((char *)mempcpy(b, "pq", 2) - b));
    return 0;
}
