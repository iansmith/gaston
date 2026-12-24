/* __env_replaced — the strings setenv made, so that the one an entry leaves
 * behind can be freed.  The others are not ours: the kernel's, or a caller's
 * of putenv.  As musl's __env_rm_add. */

extern void *realloc(void *p, unsigned long size);
extern void free(void *p);

/* old left the environment (0: none did); made is a new string of ours in it
 * (0: the new one is not ours). */
void __env_replaced(char *old, char *made) {
    static char **ours;
    static unsigned long n;
    for (unsigned long i = 0; i < n; i++) {
        if (old && ours[i] == old) {
            ours[i] = made;
            free(old);
            return;
        }
        if (!ours[i] && made) {
            ours[i] = made;
            made = 0;
        }
    }
    if (!made)
        return;
    char **more = realloc(ours, (n + 1) * sizeof *more);
    if (more) {
        ours = more;
        ours[n++] = made;
    }
}
