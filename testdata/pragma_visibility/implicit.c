#pragma GCC visibility push(hidden)
void caller(void) { not_declared(); }
extern int declared;
int *user(void) { return &declared; }
#pragma GCC visibility pop
