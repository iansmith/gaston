/* sbrk with errno: the linker's __sys_sbrk returns -1 and says no more. */

extern int errno;
extern void *__sys_sbrk(long increment);

void *sbrk(long increment)
{
    void *old = __sys_sbrk(increment);
    if (old == (void *)-1)
        errno = 12; /* ENOMEM */
    return old;
}
