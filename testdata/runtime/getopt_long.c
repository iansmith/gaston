/* getopt_long on what is wrong with a long option, and on exact names. */
#include <stdio.h>
#include <unistd.h>

/* gaston has no <getopt.h> of its own for the default runtime. */
struct option { const char *name; int has_arg; int *flag; int val; };
extern int getopt_long(int, char *const *, const char *, const struct option *, int *);

static const struct option options[] = {
    { "alpha", 0, 0, 'A' }, { "beta", 1, 0, 'B' }, { "gamma", 2, 0, 'G' },
    { "foobar", 0, 0, 'R' }, { "foobaz", 0, 0, 'Z' }, { "foo", 0, 0, 'F' },
    { 0, 0, 0, 0 }
};

static void run(const char *opts, char *a1, char *a2)
{
    char name[] = "p";
    char *argv[] = { name, a1, a2, NULL };
    int argc = a2 ? 3 : 2, c, n = 0, at = -1, missing = 0;
    optind = 0; /* a new list */
    printf("%s %s ->", a1, a2 ? a2 : "");
    while ((c = getopt_long(argc, argv, opts, options, &at)) != -1 && n++ < 8) {
        if (c == '?' || c == ':') {
            printf(" %c optopt=%d", c, optopt);
            missing |= c == ':';
        }
        else if (c == 'B' || c == 'G')
            printf(" %c(%s) at %d", c, optarg ? optarg : "null", at);
        else
            printf(" %c", c);
    }
    if (missing)
        printf("\n");
    else
        printf(" | optind %d\n", optind);
}

int main(void)
{
    static char args[][2][16] = {
        { "--nope" }, { "--nope", "-a" }, { "--beta" }, { "--alpha=1", "-a" },
        { "--beta=", "v" }, { "--beta=x=y" }, { "--beta", "v" }, { "--gamma=" },
        { "--gamma", "v" }, { "--al" }, { "--foo" }, { "--foob", "-a" },
        { "-b" }, { "-b=v" },
    };
    opterr = 0;
    for (int i = 0; i < (int)(sizeof args / sizeof args[0]); i++)
        run(":ab:", args[i][0], args[i][1][0] ? args[i][1] : NULL);
    return 0;
}
