/* An asm label on a static variable of a function names its symbol, as it
 * does for a variable of the file; the variable is the same variable. On a
 * typedef the label names nothing, and gcc takes it without a word.
 * (TestStaticLocalAsmLabel compares the symbols with gcc's.) */
int printf(const char *, ...);

typedef int number __asm__("ignored");

int next(void) {
    static number n __asm__("counter") = 40;
    {
        static int n __asm__("inner") = 7;
        n++;
        if (n == 9)
            return 1000 + n;
    }
    return ++n;
}

const char *name(int i) {
    typedef const char *text __asm__("counter");
    static const char names[][6] __asm__("table") = { "zero", "one", "two" };
    static text last __asm__("previous") = "none";
    text was = last;
    last = names[i];
    return was;
}

int main(void) {
    int a = next();
    int b = next();
    int c = next();
    printf("%d %d %d\n", a, b, c);
    name(1);
    const char *p = name(2);
    const char *q = name(0);
    printf("%s %s\n", p, q);
    return 0;
}
