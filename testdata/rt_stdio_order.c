/* printf, putchar, puts and the test helpers write in call order. */
extern int printf(const char *fmt, ...);
extern int putchar(int c);
extern int puts(const char *s);

int main(void) {
    printf("a");
    putchar('B');
    printf("c");
    print_char('D');
    printf("e");
    print_string("F");
    printf("g\n");
    puts("h");
    printf("i");
    return 0;
}
