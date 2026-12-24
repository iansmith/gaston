/* <strings.h>, on its own and through <string.h>, and <getopt.h>. */
#define _GNU_SOURCE 1
#include <getopt.h>
#include <locale.h>
#include <stdio.h>
#include <string.h>
#include <strings.h>

static int sign(int r) {
    return (r > 0) - (r < 0);
}

int main(void) {
    printf("case %d %d %d\n", strcasecmp("HeLLo", "hello"), sign(strcasecmp("abc", "ABD")), sign(strcasecmp("b", "A")));
    printf("ncase %d %d\n", strncasecmp("ABCx", "abcy", 3), sign(strncasecmp("ABCx", "abcy", 4)));
    locale_t c = newlocale(LC_ALL_MASK, "C", (locale_t)0);
    printf("locale %d %d\n", strcasecmp_l("X", "x", c), strncasecmp_l("Xa", "xb", 1, c));
    freelocale(c);
    printf("ffs %d %d %d %d\n", ffs(0), ffs(1), ffs(40), ffs((int)0x80000000u));
    printf("ffsl %d ffsll %d\n", ffsl(1L << 40), ffsll(1LL << 63));
    char s[16] = "abcabc";
    printf("index %d rindex %d\n", (int)(index(s, 'b') - s), (int)(rindex(s, 'b') - s));
    printf("bcmp %d %d\n", bcmp(s, "abc", 3) != 0, bcmp(s, "abd", 3) != 0);
    bcopy("xyz", s + 1, 3);
    printf("bcopy %s\n", s);
    bzero(s + 2, 4);
    printf("bzero %s %d\n", s, (int)strlen(s));

    static int chosen;
    static const struct option longs[] = {
        {"verbose", no_argument, &chosen, 7},
        {"output", required_argument, 0, 'o'},
        {"level", optional_argument, 0, 'l'},
        {0, 0, 0, 0},
    };
    char *argv[] = {"p", "-a", "--verbose", "file", "--output=x", "--level", "-b", "val", "--lev=3", "--", "-z", 0};
    int argc = 11, o, index_ = -1;
    for (int pass = 0; pass < 2; pass++) {
        while ((o = getopt_long(argc, argv, "ab:o:", longs, &index_)) != -1)
            printf("%d:%s:%d:%d ", o, optarg ? optarg : "-", index_, chosen);
        printf("rest");
        for (int i = optind; i < argc; i++)
            printf(" %s", argv[i]);
        printf("\n");
#ifdef __GLIBC__
        optind = 0;
#else
        optreset = 1;
        optind = 1;
#endif
    }
    char *only[] = {"p", "-verbose", "-output", "y", "-a", "-lev=2", "-aa", 0};
    optind = 0;
    chosen = 0;
    while ((o = getopt_long_only(7, only, "a", longs, 0)) != -1)
        printf("%d:%s:%d ", o, optarg ? optarg : "-", chosen);
    printf("\n");
    return 0;
}
