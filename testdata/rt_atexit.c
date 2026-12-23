/* atexit handlers run on return from main, last registered first. */
extern int atexit(void (*fn)(void));
extern int printf(const char *fmt, ...);

void first(void) { printf("first\n"); }
void second(void) { printf("second\n"); }

int main(void) {
    atexit(first);
    atexit(second);
    printf("main\n");
    return 0;
}
