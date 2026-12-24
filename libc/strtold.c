/* strtold — a long double is a double here, so it is strtod, which rounds
 * correctly. */

extern double strtod(const char *s, char **end);

long double strtold(const char *s, char **end) {
    return strtod(s, end);
}
