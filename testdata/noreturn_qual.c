/* noreturn_qual.cm — C11/GCC qualifier keywords are accepted.
   Exercises: _Noreturn on a function declaration, __inline__ function,
   __restrict__ pointer parameter, __signed__ integer declaration.
   __inline__, __restrict__ and __signed__ change nothing here. _Noreturn
   does: what follows a call of emit is not compiled, so emit must not
   return, and is called last.
   Expected: 21 50 -99 42 */

void exit(int);

_Noreturn void emit(int n) {
    output(n);
    exit(0);
}

__inline__ int triple(int x) {
    /* gaston ignores __inline__ — regular function call emitted */
    return x + x + x;
}

int sum_restrict(int * __restrict__ p, int n) {
    /* __restrict__ dropped by skipWords; pointer semantics unchanged */
    int s;
    int i;
    s = 0;
    for (i = 0; i < n; i++) {
        s = s + p[i];
    }
    return s;
}

int main(void) {
    int arr[4];
    __signed__ int x;          /* __signed__ dropped; treated as plain int */

    arr[0] = 5;
    arr[1] = 10;
    arr[2] = 15;
    arr[3] = 20;
    x = -99;

    output(triple(7));              /* 21  — __inline__ function works fine */
    output(sum_restrict(arr, 4));   /* 50  — __restrict__ param works fine */
    output(x);                      /* -99 — __signed__ int works fine */
    emit(42);                       /* 42  — and the program ends there */
    output(7);                      /* not compiled */
    return 1;
}
