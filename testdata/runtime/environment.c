/* The environment: what a constructor and main see of it, and what getenv,
 * setenv, putenv, unsetenv and clearenv do to it. */
#define _GNU_SOURCE 1
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static int early_path, early_entries;

__attribute__((constructor)) static void early(void) {
    early_path = getenv("PATH") != 0;
    while (environ[early_entries])
        early_entries++;
}

static void show(const char *name) {
    char *v = getenv(name);
    printf("%s=%s\n", name, v ? v : "(none)");
}

static int entries(const char *name) {
    int n = 0;
    size_t l = strlen(name);
    for (char **e = environ; e && *e; e++)
        n += !strncmp(*e, name, l) && (*e)[l] == '=';
    return n;
}

int main(int argc, char **argv, char **envp) {
    int n = 0;
    while (envp[n])
        n++;
    printf("envp %d constructor %d %d\n", envp == environ, early_path, early_entries == n);
    printf("after argv %d\n", envp == argv + argc + 1);

    show("GASTON_T");
    printf("set %d\n", setenv("GASTON_T", "first", 0));
    show("GASTON_T");
    printf("set %d\n", setenv("GASTON_T", "not this", 0));
    show("GASTON_T");
    printf("set %d\n", setenv("GASTON_T", "a longer second value", 1));
    show("GASTON_T");
    printf("set %d\n", setenv("GASTON_T", "3", 1));
    show("GASTON_T");
    printf("entries %d\n", entries("GASTON_T"));
    printf("grown by %d\n", (int)({ int m = 0; while (environ[m]) m++; m - n; }));

    int r;
    errno = 0;
    r = setenv("A=B", "x", 1);
    printf("set %d %d\n", r, errno == EINVAL);
    errno = 0;
    r = setenv("", "x", 1);
    printf("set %d %d\n", r, errno == EINVAL);

    static char mine[] = "GASTON_P=put";
    printf("put %d\n", putenv(mine));
    show("GASTON_P");
    mine[9] = 'c'; /* the string is part of the environment */
    show("GASTON_P");
    printf("put %d\n", putenv("GASTON_P")); /* removes */
    show("GASTON_P");

    printf("unset %d %d\n", unsetenv("GASTON_T"), unsetenv("GASTON_T"));
    show("GASTON_T");
    errno = 0;
    r = unsetenv("A=B");
    printf("unset %d %d\n", r, errno == EINVAL);

    /* A program may give environ an array of its own, or none. */
    static char *own[] = {"ONE=1", "TWO=2", 0};
    environ = own;
    show("TWO");
    setenv("THREE", "3", 1);
    printf("own untouched %d\n", own[2] == 0);
    show("ONE");
    show("THREE");
    environ = 0;
    show("ONE");
    printf("set %d\n", setenv("FOUR", "4", 1));
    show("FOUR");

    printf("clear %d %d\n", clearenv(), environ == 0 || environ[0] == 0);
    show("FOUR");
    show("PATH");
    for (int i = 0; i < 50; i++) {
        char name[16];
        sprintf(name, "N%d", i);
        setenv(name, name, 1);
    }
    show("N0");
    show("N49");
    return 0;
}
