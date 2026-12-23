/* The rounding and classification functions of <math.h> at the edges of the
 * double range. rt_round.want is what gcc prints for this file. */
#include <math.h>
#include <stdio.h>
static unsigned long B(double d){union{double d;unsigned long u;}v;v.d=d;return v.u;}
static unsigned Bf(float f){union{float f;unsigned u;}v;v.f=f;return v.u;}
int main(void){
 volatile double v[]={0.0,-0.0,4.9e-324,-4.9e-324,2.2250738585072009e-308,0.49999999999999994,-0.49999999999999994,0.5,-0.5,1.5,-1.5,2.5,-2.5,0.4,-0.4,4503599627370495.5,4503599627370496.0,4503599627370497.0,-4503599627370497.0,9007199254740993.0,1e19,-1e19,1.7976931348623157e308,-1.7976931348623157e308,__builtin_inf(),-__builtin_inf(),__builtin_nan(""),-__builtin_nan("")};
 int i; for(i=0;i<sizeof v/sizeof v[0];i++){double x=v[i]; volatile float f=x;
  printf("%d round %016lx roundf %08x rint %016lx trunc %016lx floor %016lx ceil %016lx near %016lx\n",i,B(round(x)),Bf(roundf(f)),B(rint(x)),B(trunc(x)),B(floor(x)),B(ceil(x)),B(nearbyint(x)));
  printf("%d cls %d %d %d %d %d %d\n",i,!!isnan(x),isinf(x),!!isfinite(x),!!signbit(x),!!signbit(f),fpclassify(x));
  printf("%d fma %016lx %08x\n",i,B(fma(x,x,-x)),Bf(fmaf(f,f,-f)));
 }
 return 0;}
