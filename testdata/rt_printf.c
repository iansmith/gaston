/* printf at the edges, then a sample of random doubles in every float
 * format. rt_printf.want is what gcc prints for this file. */
#include <stdio.h>
#include <limits.h>
static void fuzz(void);
int main(void){
 double v[]={0.0,-0.0,4.9e-324,2.2250738585072014e-308,0.1,0.5,1.5,2.5,0.125,1e300,1.7976931348623157e308,__builtin_inf(),-__builtin_inf(),__builtin_nan(""),123456789.987654321,1e-5,99999.95};
 int i; char b[64];
 for(i=0;i<sizeof v/sizeof v[0];i++){double x=v[i];
  printf("%d|%f|%e|%g|%.0f|%.1f|%.17g|%a|%10.3f|%-10g|%+f|% e|%#g|%010.2f|%F|%E|%G\n",i,x,x,x,x,x,x,x,x,x,x,x,x,x,x,x,x);
  if (i<9){ int n=snprintf(b,8,"%f",x); printf("%d %s\n",n,b); }
 }
 printf("%d %d %u %x %X %o\n",INT_MIN,INT_MAX,UINT_MAX,UINT_MAX,INT_MIN,INT_MIN);
 printf("%ld %ld %lu %lld %llu\n",LONG_MIN,LONG_MAX,ULONG_MAX,LLONG_MIN,ULLONG_MAX);
 printf("[%5d][%-5d][%05d][%+d][% d][%.5d][%.0d][%#x][%#o][%#x]\n",-42,-42,-42,42,42,42,0,255,8,0);
 printf("[%c][%5s][%-5s][%.2s][%*d][%.*s][%%]\n",'A',"ab","ab","abcdef",5,7,2,"xyz");
 printf("[%hd][%hhd][%zu][%td][%jd]\n",70000,300,(unsigned long)-1,(long)-1,(long)-2);
 printf("[%p]\n",(void*)0x1234);
 i=sprintf(b,"%s=%d","k",5); printf("%d %s\n",i,b);
 printf("%d\n",snprintf(0,0,"%d",12345));
 {int n=0; printf("abc%n",&n); printf(" %d\n",n);}
 {char c[4]="zzz"; printf("%d %s\n",snprintf(c,1,"hello"),c);}
 fuzz();
 return 0;}
static unsigned long s = 88172645463325252UL;
static unsigned long rnd(void){ s ^= s << 13; s ^= s >> 7; s ^= s << 17; return s; }
static void fuzz(void){
  static char b[2000];
  const char *f[] = {"%.*e","%.*f","%.*g","%#.*g","%20.*f|","%-+20.*e|","%020.*g"};
  int i,k;
  for(i=0;i<400;i++){
    union{unsigned long u;double d;}v; v.u=rnd();
    if(i%3==1) v.d=(double)(long)(rnd()%2000001-1000000)/((rnd()&1)?8:1000);
    if(i%3==2) v.u=(v.u&0x800fffffffffffffUL)|((unsigned long)(1023-30+rnd()%80)<<52);
    k=rnd()%7; int p=rnd()%22; if(i%97==0) p+=40;
    snprintf(b,sizeof b,f[k],p,v.d);
    printf("%d %d %d %s\n",i,k,p,b);
    if(i%5==0) printf("%a %.*a %A %.0f %.0e %g\n",v.d,(int)(rnd()%15),v.d,v.d,v.d,v.d,v.d);
  }
  double c[]={9.5,0.95,0.05,0.005,99.5,999.9999,-0.0001,0.6,0.4,1.0000000000000002,100,1e22,1e23,5e-324,1e-310,0x1.fffp0,0x1.08p0,0x1.18p0};
  for(i=0;i<18;i++) for(k=0;k<6;k++) printf("%.*f %.*e %.*g %.*a\n",k,c[i],k,c[i],k,c[i],k,c[i]);
  printf("%.300e\n%.200f\n%.400g\n",0.1,1e-100,5e-324);
  printf("%Lf %Lg %.3Le\n",(long double)1.5,(long double)2.5,(long double)1e10);
  printf("%i %-5i| %05.3d %+.0d| %#010x %#.5o %10.4x|\n",5,6,7,0,255,8,255);
}
