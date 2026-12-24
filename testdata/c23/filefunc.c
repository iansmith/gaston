// __func__ and its GNU spellings outside of functions: strings there too for
// gcc, one array for the file.
#include <stdio.h>
#include <string.h>

static const char *name = __func__, *again = __func__;
const char *const names[] = { __FUNCTION__, __PRETTY_FUNCTION__ + 4 };
static int length = __builtin_strlen(__PRETTY_FUNCTION__), size = sizeof __func__;
static char first = __PRETTY_FUNCTION__[0], end = __func__[0];
int array[__builtin_strlen(__func__) + 2];
_Static_assert(sizeof __PRETTY_FUNCTION__ == 10);

static int parameter(const char *file, int a[sizeof __func__]) {
    return file == name && strcmp(__func__, "parameter") == 0 ? sizeof __func__ : a[0];
}

static const char *after = __func__;

#define WHERE printf("%s: %zu\n", __FUNCTION__, sizeof __FUNCTION__)

int main(void) {
    int one = 1;
    WHERE;
    printf("'%s' %d %d\n", name, name == again, name == after);
    printf("'%s' '%s' %d %d %c %d %zu\n", names[0], names[1], length, size, first, end, sizeof array);
    printf("%d %d\n", parameter(name, &one), parameter(__func__, &one));
    return 0;
}
