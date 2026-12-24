/* putenv — the string itself becomes part of the environment, and one with
 * no '=' removes the name, as musl's. */

extern int __putenv(char *s, unsigned long n, char *made);
extern int unsetenv(const char *name);

int putenv(char *s) {
    unsigned long n = 0;
    while (s[n] && s[n] != '=')
        n++;
    if (!n || !s[n])
        return unsetenv(s);
    return __putenv(s, n, 0);
}
