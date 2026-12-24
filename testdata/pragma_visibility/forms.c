#pragma GCC visibility
#pragma GCC visibility push
#pragma GCC visibility push(
#pragma GCC visibility push(bogus)
#pragma GCC visibility push(hidden
#pragma GCC visibility push(hidden) junk
int a = 1;
#pragma GCC visibility pop junk
int b = 1;
#pragma GCC visibility pop
#pragma GCC visibility pop(hidden)
#pragma GCC visibility frob
#pragma GCC visibility push("hidden")
#pragma GCC visibility push(HIDDEN)
#define hidden default
#pragma GCC visibility push(hidden)
int c = 1;
#pragma GCC visibility pop
#define VIS push(hidden)
#pragma GCC visibility VIS
int d = 1;
