#include <stdio.h>

/* As in GCC, a bit-field wider than int has an integer type of its own width:
   arithmetic on it wraps at that width, and in the usual arithmetic conversions
   the operand with more bits decides. U shows how many bits the type of an
   expression has, G its signedness. */
struct s { unsigned long u40:40; unsigned long u33:33; long s40:40; long s35:35; unsigned long u64; unsigned u20:20; } x={1,1,1,1,1,1};
int one=1; long lo=1; unsigned long ul=1; unsigned un=1;
#define U(e) printf("%-22s %016llx\n", #e, (unsigned long long)((e)*0-1))
#define G(e) printf("%-22s %s\n", #e, ((e)*0-1) < 0 ? "signed" : "unsigned")
int main(void){
U(x.u40);U(+x.u40);U(-x.u40);U(~x.u40);U((0,x.u40));U(one?x.u40:1);U(one?x.u33:x.u40);U(x.u40=1);U(x.u40+=1);U(++x.u40);U(x.u40++);U(({x.u40;}));U(x.u40+lo);U(x.u40+ul);U(x.u40+un);U(x.u40<<1);U(1<<x.u40);U(x.u40+x.s40);U(x.u33+x.s40);U(x.s35+x.u33);U((unsigned long)x.u40);U(one?x.u40:lo);U(ul+=x.u40);
U(__extension__ x.u40);
G(x.u40+lo);G(x.s40+un);G(x.u33+x.s40);G(x.s35+x.u33);G(one?x.u40:lo);G(x.s35+x.u40);G(x.s40+x.u40);G(x.s40+ul);G(x.s35<<1);G(-x.s35);
x.u40=5; switch(x.u40-6){case -1: puts("case -1");break; default:puts("default");}
switch(x.u40){case 0x10000000005UL: puts("trunc");break; default: puts("nontrunc");}
_Bool b=x.u40<<38; printf("%d %d %d\n", b, !(x.u40<<38), (x.u40<<38)?1:0);
x.u33=1; x.s40=-3; x.s35=-9;
printf("%d %d %d\n", x.s35 < x.u40, x.s40 < x.u33, x.s35 / x.u40 == 0);
printf("%llx %llx\n", (unsigned long long)(x.s35 / x.u40), (unsigned long long)(x.u40 - 6 >> 4));
printf("%d %d\n", (0, x.u20) - 2 < 0, (x.u20 = 1) - 2 < 0);
double d=x.u40-6; printf("%f %f\n", d, (double)(x.s40-7)); 
printf("%d\n", (int)sizeof(x.u40+1));
return 0;}
