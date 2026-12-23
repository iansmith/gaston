// Type specifiers in every valid order, as variable, member, named and
// unnamed parameter, cast and sizeof operand.
int printf(const char *, ...);

#define CHECK(id, ...) \
	struct m##id { char c; __VA_ARGS__ v; }; \
	__VA_ARGS__ g##id; \
	static int unnamed##id(int, __VA_ARGS__, __VA_ARGS__); \
	static int unnamed##id(int i, __VA_ARGS__ a, __VA_ARGS__ b) { return a + b == i; } \
	static void f##id(__VA_ARGS__ p) { \
		struct m##id m; \
		m.v = p; \
		printf("%d: %d %d %d %d %d %d %d\n", id, (int)((char *)&m.v - &m.c), (int)sizeof(__VA_ARGS__), (int)sizeof g##id, \
			(int)sizeof m.v, p < 0, (__VA_ARGS__)-1 < 0, unnamed##id(5, (__VA_ARGS__)2, (__VA_ARGS__)3)); \
	}

CHECK(0, char signed)
CHECK(1, signed char)
CHECK(2, char unsigned)
CHECK(3, unsigned char)
CHECK(4, short)
CHECK(5, int short)
CHECK(6, short int)
CHECK(7, short signed)
CHECK(8, signed short)
CHECK(9, int short signed)
CHECK(10, int signed short)
CHECK(11, short int signed)
CHECK(12, short signed int)
CHECK(13, signed int short)
CHECK(14, signed short int)
CHECK(15, short unsigned)
CHECK(16, unsigned short)
CHECK(17, int short unsigned)
CHECK(18, int unsigned short)
CHECK(19, short int unsigned)
CHECK(20, short unsigned int)
CHECK(21, unsigned int short)
CHECK(22, unsigned short int)
CHECK(23, int)
CHECK(24, signed)
CHECK(25, int signed)
CHECK(26, signed int)
CHECK(27, unsigned)
CHECK(28, int unsigned)
CHECK(29, unsigned int)
CHECK(30, long)
CHECK(31, int long)
CHECK(32, long int)
CHECK(33, long signed)
CHECK(34, signed long)
CHECK(35, int long signed)
CHECK(36, int signed long)
CHECK(37, long int signed)
CHECK(38, long signed int)
CHECK(39, signed int long)
CHECK(40, signed long int)
CHECK(41, long unsigned)
CHECK(42, unsigned long)
CHECK(43, int long unsigned)
CHECK(44, int unsigned long)
CHECK(45, long int unsigned)
CHECK(46, long unsigned int)
CHECK(47, unsigned int long)
CHECK(48, unsigned long int)
CHECK(49, long long)
CHECK(50, int long long)
CHECK(51, long int long)
CHECK(52, long long int)
CHECK(53, long long signed)
CHECK(54, long signed long)
CHECK(55, signed long long)
CHECK(56, int long long signed)
CHECK(57, int long signed long)
CHECK(58, int signed long long)
CHECK(59, long int long signed)
CHECK(60, long int signed long)
CHECK(61, long long int signed)
CHECK(62, long long signed int)
CHECK(63, long signed int long)
CHECK(64, long signed long int)
CHECK(65, signed int long long)
CHECK(66, signed long int long)
CHECK(67, signed long long int)
CHECK(68, long long unsigned)
CHECK(69, long unsigned long)
CHECK(70, unsigned long long)
CHECK(71, int long long unsigned)
CHECK(72, int long unsigned long)
CHECK(73, int unsigned long long)
CHECK(74, long int long unsigned)
CHECK(75, long int unsigned long)
CHECK(76, long long int unsigned)
CHECK(77, long long unsigned int)
CHECK(78, long unsigned int long)
CHECK(79, long unsigned long int)
CHECK(80, unsigned int long long)
CHECK(81, unsigned long int long)
CHECK(82, unsigned long long int)
CHECK(83, float)
CHECK(84, double)
CHECK(85, double long)
CHECK(86, long double)
CHECK(87, __int128)
CHECK(88, __int128 signed)
CHECK(89, signed __int128)
CHECK(90, __int128 unsigned)
CHECK(91, unsigned __int128)

int static storage_after = 7;
long extern unsigned declared_later;
long unsigned declared_later = 1UL << 40;
short typedef unsigned ushort_first;

int main(void) {
	f0(-1);
	f1(-1);
	f2(-1);
	f3(-1);
	f4(-1);
	f5(-1);
	f6(-1);
	f7(-1);
	f8(-1);
	f9(-1);
	f10(-1);
	f11(-1);
	f12(-1);
	f13(-1);
	f14(-1);
	f15(-1);
	f16(-1);
	f17(-1);
	f18(-1);
	f19(-1);
	f20(-1);
	f21(-1);
	f22(-1);
	f23(-1);
	f24(-1);
	f25(-1);
	f26(-1);
	f27(-1);
	f28(-1);
	f29(-1);
	f30(-1);
	f31(-1);
	f32(-1);
	f33(-1);
	f34(-1);
	f35(-1);
	f36(-1);
	f37(-1);
	f38(-1);
	f39(-1);
	f40(-1);
	f41(-1);
	f42(-1);
	f43(-1);
	f44(-1);
	f45(-1);
	f46(-1);
	f47(-1);
	f48(-1);
	f49(-1);
	f50(-1);
	f51(-1);
	f52(-1);
	f53(-1);
	f54(-1);
	f55(-1);
	f56(-1);
	f57(-1);
	f58(-1);
	f59(-1);
	f60(-1);
	f61(-1);
	f62(-1);
	f63(-1);
	f64(-1);
	f65(-1);
	f66(-1);
	f67(-1);
	f68(-1);
	f69(-1);
	f70(-1);
	f71(-1);
	f72(-1);
	f73(-1);
	f74(-1);
	f75(-1);
	f76(-1);
	f77(-1);
	f78(-1);
	f79(-1);
	f80(-1);
	f81(-1);
	f82(-1);
	f83(-1.0);
	f84(-1.0);
	f85(-1.0);
	f86(-1.0);
	f87(-1);
	f88(-1);
	f89(-1);
	f90(-1);
	f91(-1);
	printf("%d %lu %d\n", storage_after, declared_later, (int)sizeof(ushort_first));
	printf("%d %d %d %d %d %d\n", (int)sizeof(const int), (int)sizeof(int const), (int)sizeof(unsigned const long), (int)sizeof(long const unsigned int), (int)sizeof(const short const int), (int)sizeof(long const double));
	return 0;
}
