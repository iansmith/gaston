/* anon_struct_basic.cm — anonymous struct member: fields of the inline
   struct are directly accessible on the outer struct.

   LP64 layout (struct aligned like its widest member):
     struct Outer { int a; struct{int b; int c;}; int d; }
       a        @  0  (int, 4)
       __anon_0 @  4  (anon struct: b@0 c@4, size=8, align=4)
         b      @  4  (absolute: anon_base=4 + b_offset=0)
         c      @  8  (absolute: anon_base=4 + c_offset=4)
       d        @ 12  (int, 4)
     rawEnd=16, maxAlign=4 → sizeof=16

   Expected: 1 2 3 4 16 */

struct Outer {
    int a;
    struct {
        int b;
        int c;
    };
    int d;
};

int main(void) {
    struct Outer o;
    o.a = 1;
    o.b = 2;
    o.c = 3;
    o.d = 4;
    output(o.a);                   /* 1  */
    output(o.b);                   /* 2  */
    output(o.c);                   /* 3  */
    output(o.d);                   /* 4  */
    output(sizeof(struct Outer));  /* 16 */
    return 0;
}
