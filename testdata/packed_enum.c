// "packed" on an enumerated type: the type is the smallest integer type that
// holds the constants, signed if one of them is negative. The attribute stands
// between "enum" and the tag or the brace, or after the closing brace; on a
// tag that is only referred to, and on a declarator, it changes nothing.
#include <stdio.h>

enum __attribute__((packed)) u8 { U8_A, U8_B = 255 };
enum __attribute__((__packed__)) s8 { S8_A = -1, S8_B = 127 };
enum __attribute__((packed)) u16 { U16_A = 256 };
enum __attribute__((packed)) s16 { S16_A = -1, S16_B = 128 };
enum __attribute__((packed)) u32 { U32_A = 65536 };
enum __attribute__((packed)) s32 { S32_A = -32769 };
enum __attribute__((packed)) u64 { U64_A = 0x100000000 };
enum __attribute__((packed)) s64 { S64_A = -1, S64_B = 0x80000000 };
enum after { AFTER_A, AFTER_B } __attribute__((packed));
typedef enum __attribute__((packed)) { ESCAPE, DOLLAR, BRACKET, AT, } kind;
typedef enum { T_A = -5, T_B } __attribute__((packed)) after_t;
enum plain { PLAIN_A, PLAIN_B };
enum __attribute__((packed)) plain referred;       // no definition: the type is what it was
enum plain on_declarator __attribute__((packed)); // gcc: 'packed' attribute ignored
enum __attribute__((packed)) later;
enum later { LATER_A, LATER_B };

struct between { char c; enum u16 e; char d; };
struct inside { enum __attribute__((packed)) { IN_A, IN_B } e; int i; };
struct fields { enum u8 a : 2; enum u8 b : 6; enum s8 c : 3; };
struct chars { kind k[3]; char end; };

static kind table[4] = { AT, BRACKET, DOLLAR, ESCAPE };

static enum s8 negate(enum s8 v) { return -v; }
static kind next(kind k) { return k == AT ? ESCAPE : k + 1; }

static const char *name(kind k) {
	switch (k) {
	case ESCAPE: return "escape";
	case DOLLAR: return "dollar";
	case BRACKET: return "bracket";
	default: return "at";
	}
}

int main(void) {
	printf("sizes %zu %zu %zu %zu %zu %zu %zu %zu\n", sizeof(enum u8), sizeof(enum s8), sizeof(enum u16), sizeof(enum s16),
	       sizeof(enum u32), sizeof(enum s32), sizeof(enum u64), sizeof(enum s64));
	printf("align %zu %zu %zu %zu\n", _Alignof(enum u8), _Alignof(enum s16), _Alignof(enum u32), _Alignof(enum s64));
	printf("after %zu %zu %zu, unpacked %zu %zu %zu %zu\n", sizeof(enum after), sizeof(kind), sizeof(after_t),
	       sizeof(enum plain), sizeof referred, sizeof on_declarator, sizeof(enum later));
	printf("constants %zu %zu %zu\n", sizeof(U8_B), sizeof(ESCAPE), sizeof(U64_A));
	printf("structs %zu %zu %zu %zu, offsets %zu %zu\n", sizeof(struct between), sizeof(struct inside), sizeof(struct fields),
	       sizeof(struct chars), __builtin_offsetof(struct between, e), __builtin_offsetof(struct inside, i));

	// The values wrap and compare as those of the type.
	enum u8 u = (enum u8)257;
	enum s8 s = (enum s8)255;
	enum u16 w = (enum u16)65537;
	enum s16 x = (enum s16)40000;
	printf("values %d %d %d %d, %d %d\n", u, s, w, x, (enum u8)255 > 0, (enum s8)255 < 0);
	u = U8_B;
	u++;
	s = S8_B;
	s = negate(s);
	printf("arithmetic %d %d %d\n", u, s, (int)sizeof(+u));
	printf("generic %d %d %d %d %d\n", _Generic(u, unsigned char: 1, default: 0), _Generic(s, signed char: 1, default: 0),
	       _Generic(w, unsigned short: 1, default: 0), _Generic(x, short: 1, default: 0), _Generic(U8_A, int: 1, default: 0));

	struct fields f = { U8_B, U8_B, S8_A };
	printf("fields %d %d %d\n", f.a, f.b, f.c);
	struct chars c = { { BRACKET, AT, DOLLAR }, 'x' };
	unsigned char *bytes = (unsigned char *)&c;
	printf("bytes %d %d %d %c\n", bytes[0], bytes[1], bytes[2], bytes[3]);
	for (int i = 0; i < 4; i++)
		printf("%s -> %s\n", name(table[i]), name(next(table[i])));
	return 0;
}
