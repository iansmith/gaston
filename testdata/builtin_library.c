/* A library builtin is the library function, declared or not. */
extern int printf(const char *fmt, ...);

static char buf[64];

int main(void) {
    char *heap = __builtin_malloc(16);
    __builtin_memset(buf, 0, sizeof buf);
    __builtin_memcpy(buf, "hello", 5);
    __builtin_strcpy(heap, buf);
    __builtin_strcat(heap, " there");
    printf("%s %d\n", heap, (int)__builtin_strlen(heap));
    printf("%d %d\n", __builtin_memcmp(buf, "hello", 5), __builtin_strcmp(heap, "a") > 0);
    printf("%s\n", __builtin_strchr(heap, 't'));
    __builtin_snprintf(buf, sizeof buf, "%d %.1f", __builtin_abs(-3), __builtin_fabs(-2));
    __builtin_puts(buf);
    __builtin_free(heap);
    __builtin_exit(0);
    return 1;
}
