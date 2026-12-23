int v;
int not_const = v;
char too_long[2] = "abc";
int too_many[2] = { 1, 2, 3 };
struct s { int a; } wrong_field = { .b = 1 };
int in_scalar = { 1, 2 };
void f(int p) { static int s = p; int out[2] = { [2] = 1 }; (void)s; (void)out; }
