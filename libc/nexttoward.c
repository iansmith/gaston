/* nexttoward — a long double is a double here, so it is nextafter. */

extern double nextafter(double x, double y);

double nexttoward(double x, long double y) {
    return nextafter(x, (double)y);
}
