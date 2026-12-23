__thread long other = 40;
__thread long w __attribute__((weak)) = 77;
__thread char wide[3] __attribute__((aligned(64))) = "ab";
static __thread struct { char c; long l[3]; } t = { 'y', { 4, 5, 6 } };
long *get(void) { return &other; }
long *member(void) { return &t.l[2]; } /* gcc: a relocation with an addend */
