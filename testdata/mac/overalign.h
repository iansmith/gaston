/* Bit-fields of a type that is aligned beyond its size. gcc normally begins one
 * at the next boundary of the type. clang, whose rule is that of macOS, leaves
 * one where the last ended if, from the boundary before, it ends in the type. */
typedef int int8 __attribute__((aligned(8)));
typedef char char4 __attribute__((aligned(4)));
typedef short short16 __attribute__((aligned(16)));

struct stays { char c; int8 x : 3; char d; };
struct moves { char c; int8 x : 30; char d; };
struct run { char c; int8 x : 3, y : 3, z : 30; char d; };
struct after { long long c : 60; int8 x : 3; int8 y : 3; char d; };
struct narrow { char c[3]; char4 x : 3; char4 y : 7; char d; };
struct far { char c[15]; short16 x : 9; short16 y : 9; char d; };
struct ownalign { char c; int8 x : 3 __attribute__((aligned(2))); char d; };
/* clang tests for fit before rounding up to the requested alignment.
 * x occupies bytes 2 through 4, crossing a four-byte boundary. */
struct crossing { char c; int x : 20 __attribute__((aligned(2))); char d; };
union both { char c; int8 x : 3; };

/* How large a type is and how it is aligned, in one number. */
#define SIZES(T) (long)(sizeof(T) * 100 + _Alignof(T))

long stays(struct stays v, struct stays *p);
long moves(struct moves v, struct moves *p);
long run(struct run v, struct run *p);
long after(struct after v, struct after *p);
long narrow(struct narrow v, struct narrow *p);
long far(struct far v, struct far *p);
long ownalign(struct ownalign v, struct ownalign *p);
long crossing(struct crossing v, struct crossing *p);
long both(union both v, union both *p);
