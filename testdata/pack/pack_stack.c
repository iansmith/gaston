/* The forms of #pragma pack and its stack, as gcc has them: after each pragma
   a struct shows the limit in force by its size. Macros are not expanded in
   the pragma; _Pragma works as the directive does; a pragma that gcc ignores
   with a warning changes nothing; a struct takes the limit at its closing
   brace. The test compares the output with gcc's. */
#include <stdio.h>

#define SHOW(n) struct s##n { char c; __int128 x; }; enum { size##n = sizeof(struct s##n) };
#define TWO 2
#define push pop

SHOW(0)
#pragma pack(1)
SHOW(1)
#pragma pack(2)
SHOW(2)
#pragma pack(4)
SHOW(3)
#pragma pack(8)
SHOW(4)
#pragma pack(16)
SHOW(5)
#pragma pack()
SHOW(6)
#pragma pack(0x4)
SHOW(7)
#pragma pack(0)
SHOW(8)
#pragma pack(2u)
SHOW(9)
#pragma pack(push)
SHOW(10)
#pragma pack(1)
SHOW(11)
#pragma pack(pop)
SHOW(12)
#pragma pack(push, 4)
SHOW(13)
#pragma pack(push, outer, 8)
SHOW(14)
#pragma pack(push, 1, inner)
SHOW(15)
#pragma pack(push, again)
SHOW(16)
#pragma pack(2)
SHOW(17)
#pragma pack(push, 16)
SHOW(18)
#pragma pack(pop)            /* to the alignment pushed before, not to the 2 set after it */
SHOW(19)
#pragma pack(pop, outer)     /* everything down to and with "outer" */
SHOW(20)
#pragma pack(pop)
SHOW(21)
#pragma pack(pop)            /* nothing is left: ignored */
SHOW(22)
#pragma pack(1)
#pragma pack(push, 8)
#pragma pack(2)
#pragma pack(pop)            /* the limit before the first push */
SHOW(23)
#pragma pack(push, a, 2)
#pragma pack(push, b, 4)
#pragma pack(pop, nosuch)    /* a warning, and the top goes */
SHOW(24)
#pragma pack(pop)
SHOW(25)
_Pragma("pack(4)") SHOW(26) _Pragma("pack(push, 1)") SHOW(27) _Pragma("pack(pop)") SHOW(28)
#pragma pack(TWO)            /* no macro expansion: an unknown action, ignored */
SHOW(29)
#pragma pack(push, TWO)      /* TWO is the identifier */
SHOW(30)
#pragma pack(1)
#pragma pack(pop, TWO)
SHOW(31)
/* ignored, each with a warning */
#pragma pack
#pragma pack(3)
#pragma pack(32)
#pragma pack(-1)
#pragma pack(1 + 1)
#pragma pack(1.0)
#pragma pack("1")
#pragma pack(2
#pragma pack(push, )
#pragma pack(pop, id, 2)
#pragma pack(pop, 2)
#pragma pack(push, id2, id3)
#pragma pack(shove, 2)
SHOW(32)
#pragma pack(8) junk         /* a warning, and it counts */
SHOW(33)
#pragma pack()

/* the limit at the closing brace is the struct's */
struct opened {
	char c;
#pragma pack(1)
	long l;
#pragma pack()
	char d;
	long m;
};
#pragma pack(1)
struct closed {
	char c;
	long l;
#pragma pack(2)
	char d;
	long m;
};
struct declared;
#pragma pack()
struct declared { char c; long l; };
struct holder { char c; struct closed in; };
#pragma pack(1)
typedef struct { char c; struct declared in; struct { char x; long y; } own; } packed_holder;
#pragma pack()
#undef push

int main(void)
{
	int sizes[] = {
		size0, size1, size2, size3, size4, size5, size6, size7, size8, size9, size10, size11, size12,
		size13, size14, size15, size16, size17, size18, size19, size20, size21, size22, size23,
		size24, size25, size26, size27, size28, size29, size30, size31, size32, size33,
	};
	int i;
	for (i = 0; i < (int)(sizeof sizes / sizeof sizes[0]); i++)
		printf("%d%c", sizes[i], i % 12 == 11 ? '\n' : ' ');
	printf("\n");
	printf("opened %d %d\n", (int)sizeof(struct opened), (int)_Alignof(struct opened));
	printf("closed %d %d\n", (int)sizeof(struct closed), (int)_Alignof(struct closed));
	printf("declared %d %d\n", (int)sizeof(struct declared), (int)_Alignof(struct declared));
	printf("holder %d %d\n", (int)sizeof(struct holder), (int)_Alignof(struct holder));
	printf("packed_holder %d %d\n", (int)sizeof(packed_holder), (int)_Alignof(packed_holder));
	return 0;
}
