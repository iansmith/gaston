/* fgetpos and fsetpos. picolibc's own are for the stdio it does not use here;
 * a position of this library is an offset. */
#include <stdio.h>

int fgetpos(FILE *stream, fpos_t *pos)
{
    off_t at = ftello(stream);
    if (at < 0)
        return -1;
    *pos = at;
    return 0;
}

int fsetpos(FILE *stream, const fpos_t *pos)
{
    return fseeko(stream, *pos, 0 /* SEEK_SET */) < 0 ? -1 : 0;
}
