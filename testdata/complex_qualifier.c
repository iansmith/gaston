/* gaston once dropped _Complex and gave these objects the real type, and then
 * rejected them. They are complex: see TestComplexOldPrograms. */

double _Complex identity_d(double _Complex z) {
    return z;
}

float _Complex identity_f(float _Complex z) {
    return z;
}

long double _Complex identity_ld(long double _Complex z) {
    return z;
}

double _Complex g_dc;
_Complex double g_dc2;

void main(void) {
    double _Complex a = 2;
    output((int)identity_d(a));      /* 2 */
    output((int)identity_f(3.0));    /* 3 */
    output((int)identity_ld(4.0));   /* 4 */
    g_dc = 5;
    output((int)g_dc);               /* 5 */
    g_dc2 = 6;
    output((int)g_dc2);              /* 6 */
}
