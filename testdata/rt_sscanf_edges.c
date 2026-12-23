/* sscanf as glibc behaves. rt_sscanf_edges.want is what gcc prints. */
#include <stdio.h>
#include <string.h>
static unsigned long B(double d){union{double d;unsigned long u;}v;v.d=d;return v.u;}
static unsigned Bf(float f){union{float f;unsigned u;}v;v.f=f;return v.u;}
int main(void){
 const char *f[]={"0","-0","0.1","0.5","1e308","1.7976931348623157e308","1e309","-1e400","4.9e-324","1e-400","2.2250738585072014e-308","123456789012345678901234567890","0.000000000000000000000000000001","inf","-INF","infinity","nan","NAN","0x1p4","0x1.8p1",".5","5.","-.e1","1e","e5","+3.25","  7.5x","3.14159265358979323846","1.00000000000000011102230246251565404236316680908203125","9007199254740993","100e-2",""};
 const char *s[]={"0","-0","2147483647","-2147483648","2147483648","-2147483649","4294967295","4294967296","9223372036854775807","-9223372036854775808","9223372036854775808","18446744073709551615","18446744073709551616","99999999999999999999","-1","+17","0x1f","0X1F","017","09","0b1","  42abc","abc","","-","0x","12 34"};
 int i;
 for(i=0;i<sizeof f/sizeof f[0];i++){double d=-7;float g=-7;int a=sscanf(f[i],"%lf",&d);int b=sscanf(f[i],"%f",&g);printf("f%d %d %016lx %d %08x\n",i,a,B(d),b,Bf(g));}
 for(i=0;i<sizeof s/sizeof s[0];i++){
  int d=-7,x=-7,o=-7,n=-7; unsigned u=7; long l=-7,li=-7; unsigned long ul=7; long long ll=-7;
  int r1=sscanf(s[i],"%d",&d),r2=sscanf(s[i],"%i",&n),r3=sscanf(s[i],"%u",&u),r4=sscanf(s[i],"%x",&x),r5=sscanf(s[i],"%o",&o),r6=sscanf(s[i],"%ld",&l),r7=sscanf(s[i],"%lu",&ul),r8=sscanf(s[i],"%lld",&ll),r9=sscanf(s[i],"%li",&li);
  printf("s%d %d:%d %d:%d %d:%u %d:%x %d:%o %d:%ld %d:%lu %d:%lld %d:%ld\n",i,r1,d,r2,n,r3,u,r4,x,r5,o,r6,l,r7,ul,r8,ll,r9,li);
 }
 {int a,b,n=-1,r; char w[32],c[8]="",set[32]; short h; signed char hh; unsigned long z;
  r=sscanf("12 34","%d %d%n",&a,&b,&n); printf("%d %d %d %d\n",r,a,b,n);
  r=sscanf("hello world","%s%n",w,&n); printf("%d %s %d\n",r,w,n);
  r=sscanf("abcdef","%3c",c); printf("%d %.3s\n",r,c);
  r=sscanf("aaabbb123","%[a]%[^0-9]",w,set); printf("%d %s %s\n",r,w,set);
  r=sscanf("70000 300","%hd %hhd",&h,&hh); printf("%d %d %d\n",r,h,hh);
  r=sscanf("123456","%3d%2d",&a,&b); printf("%d %d %d\n",r,a,b);
  r=sscanf("-12345","%4d",&a); printf("%d %d\n",r,a);
  r=sscanf("1,2","%d,%d",&a,&b); printf("%d %d %d\n",r,a,b);
  r=sscanf("1 2","%*d %d",&a); printf("%d %d\n",r,a);
  r=sscanf("","%d",&a); printf("%d\n",r);
  r=sscanf("   ","%s",w); printf("%d\n",r);
  r=sscanf("%5","%%%d",&a); printf("%d %d\n",r,a);
  r=sscanf("99","%zu",&z); printf("%d %lu\n",r,z);
  { float x=0; r=sscanf("1.23456","%4f",&x); printf("%d %08x\n",r,Bf(x)); }
  { long double q=0; r=sscanf("2.5","%Lf",&q); printf("%d %d\n",r,q==2.5L); }
  { void *p=0; r=sscanf("0x1234","%p",&p); printf("%d %p\n",r,p); }
 }
 return 0;}
