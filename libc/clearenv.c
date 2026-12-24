/* clearenv — leave no environment, as musl's. */

extern char **environ;
extern void __env_replaced(char *old, char *made);

int clearenv(void) {
    char **e = environ;
    environ = 0;
    if (e)
        while (*e)
            __env_replaced(*e++, 0);
    return 0;
}
