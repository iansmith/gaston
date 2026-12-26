/* nexttowardf — the float next to x in the direction of y, which is compared
 * as a double, so that y between two floats is not rounded onto one of them. */

float nexttowardf(float x, long double toward) {
    double y = (double)toward;
    union {
        float f;
        unsigned int u;
    } v = {x};
    if (x != x || y != y)
        return x + (float)y;
    if ((double)x == y)
        return (float)y;
    if (x == 0) {
        v.u = y < 0 ? 0x80000001u : 1u;
    } else if ((x < y) == (x > 0)) {
        v.u++; /* away from zero */
    } else {
        v.u--;
    }
    return v.f;
}
