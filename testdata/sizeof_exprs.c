/* sizeof_exprs.cm — sizeof used in arithmetic expressions and as loop bound.
   Byzantine test for item 6: sizeof(local array) used as a computed value,
   as a divisor (element count), in comparisons, and indirectly via a function.
   Mixes items 6 + 8 (promotion: the division result stays as int).

   Expected: 20 4 2 3 0 0 */

int sum_n(int *p, int n) {
    int s;
    int i;
    s = 0;
    i = 0;
    while (i < n) {
        s = s + p[i];
        i = i + 1;
    }
    return s;
}

void main(void) {
    int arr[5];
    int i;
    int n;
    i = 0;
    while (i < 5) {
        arr[i] = i + 1;   /* 1, 2, 3, 4, 5 */
        i = i + 1;
    }

    output(sizeof(arr));                       /* 20 = 5 * 4 */
    output(sizeof(int));                       /* 4 — LP64 C ABI */
    n = sizeof(arr) / 8;                       /* 20 / 8 = 2 */
    output(n);                                 /* 2 */
    output(sum_n(&arr, n));                    /* 1+2 = 3 */
    output(sizeof(arr) == 40);                 /* 0 (false: 20) */
    output(sizeof(arr) == sizeof(int));        /* 0 (false: 20 != 4) */
}
