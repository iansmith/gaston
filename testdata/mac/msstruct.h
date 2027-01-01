/* Structures with the Microsoft layout of bit-fields (GAST-181). A bit-field
 * joins the unit of the one before it only if both types have the same size;
 * otherwise it begins a unit of its own type, and what follows begins after
 * that unit. A field of width zero closes the unit only after a bit-field. */
#pragma ms_struct on
struct ticket { unsigned x : 12; unsigned char y : 7; unsigned z : 28; unsigned a : 4; unsigned b : 5; };
struct mixed { int a : 3; char b; long long c : 2; short d; };
struct zero { char c : 1; int : 0; char d; };
struct after { char c; int : 0; char d; };
struct unnamed { char c; int : 3; char d; };
#pragma ms_struct off
struct attr { int a : 3; char b; unsigned c : 12; unsigned char d : 7; } __attribute__((ms_struct));
union either { int a : 3; char b; };
union bits { int a : 3; char b : 2; };
#pragma pack(push, 1)
struct packed1 { char c; int x : 3; char d; short e : 9; };
#pragma pack(pop)
struct plain { unsigned x : 12; unsigned char y : 7; unsigned z : 28; unsigned a : 4; unsigned b : 5; };

/* How large a type is and how it is aligned, in one number. */
#define SIZES(T) (long)(sizeof(T) * 100 + _Alignof(T))

long ticket(struct ticket v, struct ticket *p);
long mixed(struct mixed v, struct mixed *p);
long zero(struct zero v, struct zero *p);
long after(struct after v, struct after *p);
long unnamed(struct unnamed v, struct unnamed *p);
long attr(struct attr v, struct attr *p);
long either(union either v, union either *p);
long bits(union bits v, union bits *p);
long packed1(struct packed1 v, struct packed1 *p);
long plain(struct plain v, struct plain *p);
