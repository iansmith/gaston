/* Expressions that are not integer constant expressions. */
int n = 3;
int by_var[n];
int by_unknown[UNDECLARED];
int negative[2 - 3];
enum { E = n };
struct s { int w : 1.5; };
int main(void)
{
	int ok[n];
	static int fixed[n];
	int started[n] = { 1 };
	return ((int[n]){ 1 })[0];
}
