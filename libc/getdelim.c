/* getdelim and getline, as POSIX has them. picolibc's own write one byte past
 * the buffer, leave a last line without its delimiter unterminated and return
 * 0 at the end of the file. */
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>

long getdelim(char **line, size_t *size, int delim, FILE *stream)
{
    if (!line || !size) {
        errno = EINVAL;
        return -1;
    }
    if (!*line)
        *size = 0;

    size_t len = 0;
    for (;;) {
        int c = getc(stream);
        if (c == EOF) {
            if (len == 0 || !feof(stream))
                return -1;
            break;
        }
        /* Room for this byte and the null byte. */
        if (len + 2 > *size) {
            size_t wider = *size < 64 ? 128 : *size * 2;
            char *moved = realloc(*line, wider);
            if (!moved) {
                errno = ENOMEM;
                return -1;
            }
            *line = moved;
            *size = wider;
        }
        (*line)[len++] = (char)c;
        if (c == (unsigned char)delim)
            break;
    }
    (*line)[len] = '\0';
    return (long)len;
}

long getline(char **line, size_t *size, FILE *stream)
{
    return getdelim(line, size, '\n', stream);
}
