/* The attributes of a function that is declared with typeof(a function). */
int printf(const char *, ...);
int f(int a) { return a + 1; }
__attribute__((aligned(256))) int wide(int a) { return a + 2; }

extern __typeof__(f) made __attribute__((constructor));
extern __typeof__(*&f) unmade __attribute__((destructor));
extern __typeof__(f) at __attribute__((aligned(512)));
extern __typeof__(wide) copied __attribute__((copy(wide)));
extern __typeof__(made) also __attribute__((copy(made)));
__typeof__(f) front __attribute__((section("front_text"), used, no_instrument_function));
extern __typeof__(f) other __attribute__((alias("wide"), copy(wide)));
static int calls;

int pad1(int a) { return a; }
int made(int a) { calls++; return 0; }
int pad2(int a) { return a; }
int at(int a) { return a + 3; }
int pad3(int a) { return a; }
int copied(int a) { return a + 4; }
int also(int a) { calls += 10; return 0; }
int unmade(int a) { printf("unmade\n"); return 0; }
int front(int a) { return a + 5; }

int main(void) {
  printf("calls %d\n", calls);
  printf("%d %d %d\n", (int)((unsigned long)wide % 256), (int)((unsigned long)at % 512), (int)((unsigned long)copied % 256));
  printf("%d %d %d %d\n", at(1), copied(1), front(1), other(1));
  return 0;
}
