/* Attributes of bit-fields without a name count for the layout as those of
   named ones do; #pragma pack does not limit the alignment of ":0". */
int printf(const char *, ...);

struct A { int a; unsigned long : 24 __attribute__((packed)); int b; };
struct B { char a; int : 3 __attribute__((aligned(8))); char b; };
struct C { char a; int : 0 __attribute__((aligned(16))); char b; };
struct D { char a; int : 3 __attribute__((unused)), x : 4; char b; };
struct E { char a; int k : 5; int : 7 __attribute__((packed, aligned(2))); char b; } __attribute__((packed));
#pragma pack(push, 2)
struct F { char a; char : 0 __attribute__((aligned(16))); char b; };
struct G { char a; long : 7 __attribute__((aligned(16))); char b; };
#pragma pack(pop)

#define P(S) printf(#S " %zu %zu %zu\n", sizeof(S), _Alignof(S), __builtin_offsetof(S, b))

static void variable(int n)
{
	struct V { char a[n]; int : 0 __attribute__((aligned(16))); char b; };
	struct W { char a[n]; int : 3 __attribute__((aligned(8))); int x : 4; char b; };
	P(struct V);
	P(struct W);
}

int main(void)
{
	P(struct A); P(struct B); P(struct C); P(struct D); P(struct E); P(struct F); P(struct G);
	variable(1);
	variable(17);
	return 0;
}
