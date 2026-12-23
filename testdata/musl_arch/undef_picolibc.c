/* sbrk belongs to the picolibc runtime, which musl mode does not emit. */
void *sbrk(long);

void _start_c(long *p) { sbrk(0); }
