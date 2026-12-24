/* Braces around the initializer of a scalar that is a part of an initializer,
   or a second pair: gcc 13 warns by default, once for each pair. The braces of
   a whole initializer are standard C (C11 6.7.9p11). See
   TestScalarBracesWarning. */
struct s { int a, b; };
struct n { int a[2]; struct s s; char *p; double d; int f : 3; };
enum e { A };
int a1 = {{1}};
int a2 = {{{1}}};
int a3[2] = {{1}, 2};
int a4[2] = {{{1}}, [1] = {2}};
struct s a5 = {{1}, .b = {2}};
struct n a6 = {{{1}, 2}, {3, {4}}, {"abc"}, {5}, {6}};
char *a7[] = {{"abc"}};
char a8[4] = {{'a'}, 'b'};
int a9[2][2] = {{1, {2}}, {{3}, 4}};
_Complex double b1 = {{1}};
enum e b2 = {{A}};
_Bool b3 = {{1}};
union { int a; char c; } b4 = {{1}};
int b5[4] = {[0 ... 2] = {1}};
int b6 = {
	{1}};
int b7[] = {
	1,
	{
		2
	},
};
int b8 = {{}};
int b9 = {{1, 2}};
int c1[1] = {1, {2}};
int *c2 = (int[]){{1}, 2};
int c3 = sizeof((int[]){{1}, 2});
int c4(int n) {
	int a[2] = {{n}, n};
	static int b = {{1}};
	struct s s = {n, {n}};
	for (int i = {{0}}; i < 1; i++)
		;
	return a[0] + b + s.a + (int){{n}} + ({ int c = {{n}}; c; });
}
/* No warning. */
int d1 = {1};
char d2[] = {"abc"};
struct n d3 = {{1, 2}, {3, 4}, "abc", 5, 6};
struct { char a[4]; } d4 = {{"abc"}};
int d5[2][2] = {{1, 2}, {3}};
int d6(int n) { int a = {n}; return a + (int){n}; }
struct { struct { int a; }; int b; } d7 = {{1}, 2};
