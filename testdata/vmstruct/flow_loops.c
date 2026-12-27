// for, while and do with such objects inside, left by continue and break: no growth of the stack.
#include <stdio.h>
#include <string.h>
int main(void) {
  long t = 0;
  for (int i = 1; i <= 100000; i++) {
    struct S { char a[i % 7000 + 1]; int k; } s;
    s.k = i; s.a[i % 7000] = 1;
    if (i % 3 == 0) continue;
    t += s.k + (long)sizeof s + s.a[i % 7000];
  }
  int n = 0;
  while (n < 50000) { struct S { int a[n % 1000 + 1]; } s; s.a[n % 1000] = n; t += s.a[n % 1000]; if (++n == 49000) break; }
  do { struct S { int a[n]; } s[2]; s[1].a[n - 1] = n; t += s[1].a[n - 1]; } while (++n < 49020);
  printf("%ld\n", t);
  return 0;
}
