/* exit() flushes a line that stdout has not finished. */
extern void exit(int status);
extern int printf(const char *fmt, ...);

int main(void) {
    printf("no newline");
    exit(0);
    return 0;
}
