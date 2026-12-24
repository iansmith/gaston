#define _GNU_SOURCE
#include <unistd.h>
#include <stdio.h>
int main(void) {
    char p[] = "p", o1[] = "-a", o2[] = "-b", o3[] = "val", o4[] = "-z", o5[] = "rest";
    char *argv[] = {p, o1, o2, o3, o4, o5, NULL};
    int c;
    opterr = 0;
    /* The default runtime's getopt sets optopt to '?', not to the option. */
    while ((c = getopt(6, argv, "ab:")) != -1)
        printf("%c %s\n", c, c == 'b' ? optarg : "-");
    printf("%d %s\n", optind, argv[optind]);
    char out[7] = {0};
    swab("badcfe", out, 6);
    printf("%s %d\n", out, environ != NULL);
    return 0;
}
