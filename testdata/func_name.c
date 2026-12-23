#include <stdio.h>
#include <string.h>

/* C11 6.4.2.2: every function declares static const char __func__[]. */
static const char *name(void) { return __func__; }
static const char *name_again(void) {
    {
        const char *p = __func__;
        return p == __func__ ? p : "two objects";
    }
}

#define WHERE(p) snprintf(p, sizeof p, "%s:%s", __func__, __FUNCTION__)

static int size(int n) {
    char same[sizeof __func__];
    _Static_assert(sizeof __func__ == 5, "size");
    const char (*p)[sizeof "size"] = &__func__;
    return n + (int)sizeof same + (int)strlen(*p) + __func__[1];
}

int main(void) {
    char buf[40];
    WHERE(buf);
    printf("%s %s %s %s\n", buf, name(), name_again(), __PRETTY_FUNCTION__);
    printf("%d %d\n", size(100), name() == name());
    return 0;
}
