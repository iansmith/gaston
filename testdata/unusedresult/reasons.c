[[nodiscard("")]] int a(void);
[[nodiscard(L"wide")]] int b(void);
[[nodiscard("a\"b\\" "c\n\x41 é %d ?")]] int c(void);
[[nodiscard("nul\0x")]] int d(void);
struct [[nodiscard("of type")]] s { int i; } e(void);
[[nodiscard("own")]] struct s f(void);
void t(void)
{
	a();
	b();
	c();
	d();
	e();
	f();
}
