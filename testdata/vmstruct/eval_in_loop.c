// In a loop the declaration is passed again: a new size each time.
#include <stdio.h>
#include <string.h>
int main(void) {
  for (int i = 1; i < 6; i++) {
    struct S { char a[i]; short h; } s;
    s.h = i; memset(s.a, i, i);
    printf("%d %d %d\n", (int)sizeof s, (int)((char *)&s.h - (char *)&s), s.a[i - 1]);
  }
  int n = 1;
again:;
  struct T { int a[n]; char c; } t;
  t.c = n;
  printf("%d %d\n", (int)sizeof t, t.c);
  if (n++ < 4) goto again;
  return 0;
}
