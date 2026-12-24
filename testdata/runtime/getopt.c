/* getopt as POSIX has it, on cases where musl and glibc agree. */
#include <stdio.h>
#include <string.h>
#include <unistd.h>

static void run(const char *opts, char *a1, char *a2, char *a3)
{
    char name[] = "p";
    char *argv[] = { name, a1, a2, a3, NULL };
    int argc = 1, c, n = 0, missing = 0;
    while (argc < 4 && argv[argc])
        argc++;
    optind = 0; /* a new list */
    printf("%s:", opts);
    for (int i = 1; i < argc; i++)
        printf(" %s", argv[i]);
    printf(" ->");
    while ((c = getopt(argc, argv, opts)) != -1 && n++ < 8) {
        if (c == '?' || c == ':') {
            printf(" %c optopt=%c", c, optopt);
            missing |= optopt == 'b';
        }
        else if (c == 1 || c == 'b')
            printf(" %c(%s)", c == 1 ? '1' : c, optarg ? optarg : "null");
        else
            printf(" %c", c);
    }
    /* After a missing argument musl and glibc leave optind at different
       places. */
    if (missing)
        printf("\n");
    else
        printf(" | optind %d\n", optind);
}

int main(void)
{
    /* Before the first call. */
    printf("optind %d opterr %d\n", optind, opterr);
    char name[] = "p", a[] = "-a", x[] = "x";
    char *first[] = { name, a, x, NULL };
    int c = getopt(3, first, "a");
    printf("%c optind %d\n", c, optind);

    /* Messages go to standard error: not with a leading ':', nor with
       opterr 0. */
    if (!freopen("errors", "w", stderr))
        return 1;
    run(":ab:", "-x", "-b", NULL);
    opterr = 0;
    run("ab:", "-x", "-b", NULL);
    opterr = 1;
    fflush(stderr);
    printf("messages %ld\n", ftell(stderr));
    run("ab:", "-x", NULL, NULL);
    fflush(stderr);
    printf("messages %d\n", ftell(stderr) > 0);

    run("ab:", "-axa", NULL, NULL);
    run("ab:", "-bfoo", "-a", NULL);
    run("ab:", "-b", "-a", NULL);
    run("ab::", "-bfoo", "-b", "x");
    run("ab:", "--", "-a", NULL);
    run("ab:", "-", NULL, NULL);
    run("+ab:", "-", "-a", NULL);
    run("+ab:", "x", "-a", NULL);
    run("-ab:", "x", "-a", NULL);
    run("ab:", "-b=v", NULL, NULL);
    run("ab::", "-b=", NULL, NULL);
    run("a:", "-:", NULL, NULL);
    run("ab:", "--a", NULL, NULL);
    return 0;
}
