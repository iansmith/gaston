/* fgetpos and fsetpos. picolibc's own are for the stdio it does not use here;
 * a position of this library is an offset. */
#include <errno.h>
#include <stdio.h>

int fgetpos(FILE *stream, fpos_t *pos)
{
    off_t at = ftello(stream);
    if (at < 0) {
        /* The default runtime's lseek returns the kernel's negated error
         * number and leaves errno alone; C wants errno set here. */
        if (at < -1)
            errno = (int)-at;
        return -1;
    }
    *pos = at;
    return 0;
}

int fsetpos(FILE *stream, const fpos_t *pos)
{
    return fseeko(stream, *pos, 0 /* SEEK_SET */) < 0 ? -1 : 0;
}
