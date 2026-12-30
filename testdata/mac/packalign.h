/* Bit-fields with an aligned attribute of their own under #pragma pack. gcc
 * limits the alignment as the pragma limits every other, so the field begins
 * at the next such boundary. clang, whose rule is that of macOS, takes an
 * alignment beyond the limit away: the field begins at the next bit. One
 * within the limit moves the field for both. */
#define A(n) __attribute__((aligned(n)))

#pragma pack(push, 1)
struct beyond { char c; int x : 3; A(16) int y : 3; char e; };
struct within { char c; int x : 3; A(1) int y : 3; char e; };
struct mixed { int x : 12; char y : 6; long long z : 63; A(16) char a : 4; long long b : 2; char e; };
struct nameless { char c; int x : 3; A(16) int : 3; char e; };
struct both { char c; int x : 3; A(16) int y : 3; char e; } __attribute__((packed));
#pragma pack(pop)
#pragma pack(push, 2)
struct beyond2 { char c; char x : 2; A(16) char y : 3; char e; };
struct within2 { char c; char x : 2; A(2) char y : 3; char e; };
#pragma pack(pop)
#pragma pack(push, 4)
struct beyond4 { char c; int x : 3; A(8) int y : 3; char e; };
struct within4 { char c; int x : 3; A(4) int y : 3; char e; };
#pragma pack(pop)
/* Without the pragma the attribute moves the field, in a packed structure too. */
struct alone { char c; int x : 3; A(16) int y : 3; char e; } __attribute__((packed));

/* How large a type is and how it is aligned, in one number. */
#define SIZES(T) (long)(sizeof(T) * 100 + _Alignof(T))

long beyond(struct beyond v, struct beyond *p);
long within(struct within v, struct within *p);
long mixed(struct mixed v, struct mixed *p);
long nameless(struct nameless v, struct nameless *p);
long both(struct both v, struct both *p);
long beyond2(struct beyond2 v, struct beyond2 *p);
long within2(struct within2 v, struct within2 *p);
long beyond4(struct beyond4 v, struct beyond4 *p);
long within4(struct within4 v, struct within4 *p);
long alone(struct alone v, struct alone *p);
