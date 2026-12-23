/* strtod, strtof and atof. rt_strtod.want is what gcc prints for this file.
 * Left out: the payload of "NAN(12)" and a float that only rounds up when
 * parsed directly. */
#include <stdio.h>
#include <stdlib.h>
#include <errno.h>
static unsigned long B(double d){union{double d;unsigned long u;}v;v.d=d;return v.u;}
static unsigned Bf(float f){union{float f;unsigned u;}v;v.f=f;return v.u;}
int main(void){
 const char *f[]={"0","-0","0.1","1e308","1.7976931348623157e308","1.7976931348623159e308","1e309","-1e400","4.9e-324","2.4703282292062328e-324","1e-400","2.2250738585072014e-308","2.2250738585072011e-308","123456789012345678901234567890","inf","-INF","infinity","nan","0x1p4","0x1.8p1","0X.8P-3",".5","5.","-.e1","1e","e5","+3.25","  7.5x","3.14159265358979323846","1.00000000000000011102230246251565404236316680908203125","1.00000000000000011102230246251565404236316680908203126","9007199254740993","1.4e-45","0.30000000000000004","",0};
 int i; for(i=0;f[i];i++){char *e,*e2; errno=0; double d=strtod(f[i],&e); int er=errno; float g=strtof(f[i],&e2);
  printf("%d %016lx %d %d %08x %d %016lx\n",i,B(d),(int)(e-f[i]),er,Bf(g),(int)(e2-f[i]),B(atof(f[i])));}
 return 0;}
