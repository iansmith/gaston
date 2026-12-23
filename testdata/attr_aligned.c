/* __attribute__((aligned)) on a struct raises its alignment and size */
struct __attribute__((aligned(16))) aligned_s {
    int x;
    int y;
};

void main(void) {
    struct aligned_s s;
    s.x = 3;
    s.y = 7;
    output(s.x + s.y);           /* 10 */
    output(sizeof(struct aligned_s));  /* 16: rounded up to the alignment */
}
