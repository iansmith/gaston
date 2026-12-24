#define _GNU_SOURCE
#include <locale.h>
#include <time.h>
int setenv(const char *, const char *, int);
#include <stdio.h>
int main(void) {
    time_t t = 1000000000;
    struct tm a, b;
    char s[64], u[64];
    setenv("TZ", "UTC0", 1);
    tzset();
    printf("%d ", gmtime_r(&t, &a) == &a);
    printf("%d\n", localtime_r(&t, &b) == &b);
    printf("%d-%d-%d %d:%d:%d %d %d %d\n", a.tm_year, a.tm_mon, a.tm_mday, a.tm_hour, a.tm_min, a.tm_sec,
           a.tm_wday, a.tm_yday, b.tm_hour);
    printf("%s", asctime_r(&a, s));
    printf("%s", ctime_r(&t, u));
    locale_t c = newlocale(LC_ALL_MASK, "C", (locale_t)0);
    strftime_l(s, sizeof s, "%A %d %B %Y %H:%M", &a, c);
    puts(s);
    struct tm p = {0};
    char *end = strptime("2001-09-09 01:46:40!", "%Y-%m-%d %H:%M:%S", &p);
    printf("%s %d %d %d ", end, p.tm_year, p.tm_mon, p.tm_mday);
    printf("%lld\n", (long long)timegm(&p));
    return 0;
}
