/* Structures with bit-fields that have no name. Such a bit-field moves what
 * follows it to a boundary of its type, and on macOS that is all it does:
 * AAPCS64 has it align the structure as well. */
struct zero { char c; int : 0; char d; };
struct gap { char c; long long : 3; char d; };
struct wide { char c; unsigned long long : 40; char d; };
struct two { short s; char c; int : 0; long long : 0; char d; };
struct last { char c; int : 0; };
struct inside { char c; struct last in; char d; };
struct packed { unsigned x : 5, y : 5, : 0, z : 5; char a : 5; short b : 5; } __attribute__((packed));
struct own { char c; int : 0 __attribute__((aligned(8))); char d; };
struct ownbits { char c; int : 3 __attribute__((aligned(8))); char d; };
union either { char c; long long : 5; };
#pragma pack(2)
struct limited { char c; long long : 0; int x; };
#pragma pack()
/* With a name it aligns the structure on macOS too. */
struct named { char c; long long x : 3; char d; };

/* How large a type is and how it is aligned, in one number. */
#define SIZES(T) (long)(sizeof(T) * 100 + _Alignof(T))

long zero(struct zero v, struct zero *p);
long gap(struct gap v, struct gap *p);
long wide(struct wide v, struct wide *p);
long two(struct two v, struct two *p);
long inside(struct inside v, struct inside *p);
long packed(struct packed v, struct packed *p);
long own(struct own v, struct own *p);
long ownbits(struct ownbits v, struct ownbits *p);
long either(union either v, union either *p);
long limited(struct limited v, struct limited *p);
long named(struct named v, struct named *p);
