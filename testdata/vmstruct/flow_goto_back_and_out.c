// goto backwards over the declaration, out of the scope, and to a label behind the scope; the storage is given back.
#include <stdio.h>
#include <string.h>
static unsigned f(int n, int times) {
  unsigned t = 0;
back:
  {
    struct S { char a[n]; int k; } s;
    memset(&s, 0, sizeof s);
    s.k = times;
    t += s.k + (unsigned)sizeof s;
    if (times == 0) goto out;
    times--;
    if (times & 1) goto back;
  }
  goto back;
out:
  return t;
}
int main(void) { printf("%u\n", f(3, 5)); printf("%u\n", f(4000, 100000) & 0xffff); return 0; }
