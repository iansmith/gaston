/* <regex.h>: basic and extended expressions, subexpressions, the flags. */
#include <regex.h>
#include <stdio.h>

static void match(const char *pattern, int cflags, const char *text, int eflags) {
    regex_t re;
    regmatch_t m[4];
    int r = regcomp(&re, pattern, cflags);
    if (r) {
        printf("%s: compile %d\n", pattern, r != 0);
        return;
    }
    r = regexec(&re, text, 4, m, eflags);
    printf("%s ~ %s: %d", pattern, text, r);
    if (!r && !(cflags & REG_NOSUB))
        for (int i = 0; i <= (int)re.re_nsub && i < 4; i++)
            printf(" [%ld,%ld)", (long)m[i].rm_so, (long)m[i].rm_eo);
    printf("\n");
    regfree(&re);
}

int main(void) {
    match("a(b+)c", REG_EXTENDED, "xxabbbcx", 0);
    match("a\\(b*\\)c", 0, "ac abc", 0);
    match("([0-9]+)\\.([0-9]+)", REG_EXTENDED, "version 12.34", 0);
    match("cat|dog", REG_EXTENDED, "hotdog", 0);
    match("cat|dog", 0, "hotdog", 0);
    match("a{2,3}", REG_EXTENDED, "caaaat", 0);
    match("a\\{2\\}", 0, "caat", 0);
    match("^ab?$", REG_EXTENDED, "a", 0);
    match("[[:upper:]][[:digit:]]+", REG_EXTENDED, "id X42;", 0);
    match("hello", REG_EXTENDED | REG_ICASE, "HeLLo", 0);
    match("hello", REG_EXTENDED, "HeLLo", 0);
    match("(a)(b)", REG_EXTENDED | REG_NOSUB, "ab", 0);
    match("^two$", REG_EXTENDED | REG_NEWLINE, "one\ntwo\nthree", 0);
    match("^two$", REG_EXTENDED, "one\ntwo\nthree", 0);
    match("one.two", REG_EXTENDED | REG_NEWLINE, "one\ntwo", 0);
    match("one.two", REG_EXTENDED, "one\ntwo", 0);
    match("^a", REG_EXTENDED, "a", REG_NOTBOL);
    match("a$", REG_EXTENDED, "a", REG_NOTEOL);
    match("\\(x.\\)\\1", 0, "xyxy", 0);
    match("a(", REG_EXTENDED, "a(", 0);
    match("[z-a]", REG_EXTENDED, "m", 0);

    regex_t re;
    int r = regcomp(&re, "(", REG_EXTENDED);
    char msg[128] = "";
    size_t n = regerror(r, &re, msg, sizeof msg);
    printf("paren %d message %d\n", r == REG_EPAREN, n > 1 && msg[0] != 0);
    return 0;
}
