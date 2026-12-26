/* Everything that the language does with a long double: operators, conversions,
   calls, varargs, aggregates, the builtins and complex arithmetic, by the bits
   of the results. language.want is what gcc prints. */
typedef long double L; typedef unsigned __int128 u128; typedef __int128 i128; typedef _Complex long double CL;
int printf(const char*,...); 
static void P(const char*n,L x){ union{L l;unsigned long u[2];}v; v.l=x; printf("%s %016lx%016lx\n",n,v.u[1],v.u[0]); }
#define p(e) P(#e,e)
#define I(e) printf("%s %ld\n",#e,(long)(e))
volatile L va=1.1L, vb=-2.7L, vz=0, vn, vi; L g1=3; struct S{char c;L l;int i;}; struct H2{L a,b;}; struct H4{L a[4];}; struct M{L a;double b;};
struct S fs(struct S s,L k){s.l*=k;s.c++;s.i--;return s;}
struct H2 fh(struct H2 h,int i,L k){h.a+=k;h.b-=i;return h;}
struct H4 fh4(double d,struct H4 h,L a,L b,L c,L e,L f){h.a[0]=a+d;h.a[1]=b*c;h.a[2]=e-f;return h;}
struct M fm(struct M m){m.a=m.a*m.b;return m;}
CL cm(CL a,CL b){return a*b;} CL cdv(CL a,CL b){return a/b;} CL ca(CL a,L b){return a+b;}
L many(int i,L a,L b,L c,L d,L e,L f,L g,L h,L j,int k,L l){return a-b+c-d+e-f+g-h+j*k-l+i;}
#define va_arg __builtin_va_arg
L vf(int n,...){__builtin_va_list ap;L s=0;__builtin_va_start(ap,n);for(int i=0;i<n;i++){s+=va_arg(ap,int);s*=va_arg(ap,L);struct H2 h=va_arg(ap,struct H2);s+=h.a-h.b;s-=va_arg(ap,double);}__builtin_va_end(ap);return s;}
int side; L sf(void){side++;return 2.5L;}
L arr[3]={1,2,3}; L *pa=arr;
_Atomic int ai;
int main(void){
 L a=va,b=vb; float f=1.5f; double d=0.1; vi=1/vz; vn=vz/vz;
 p(a+b);p(a-b);p(a*b);p(a/b);p(-a);p(+a);p(a+1);p(a+1.5f);p(a*d);p(a=b);p(a+=1);p(a++);p(a);p(--a);p(a--);p(a*=d);p(d+=a);p(f=a);p((L)f);
 I(a<b);I(a<=b);I(a>b);I(a>=b);I(a==b);I(a!=b);I(!a);I(a&&b);I(vz||0);I(a?1:2);p(a?a:b);p(vz?:b);p(1?a:2);I((_Bool)a);I((_Bool)vz);
 I(vn<a);I(vn!=vn);I(vn==vn);I(!vn);I(vn>=a);
 I(__builtin_isless(a,b));I(__builtin_islessequal(a,vn));I(__builtin_isgreater(a,b));I(__builtin_isgreaterequal(a,1.0));I(__builtin_islessgreater(a,b));I(__builtin_isunordered(a,vn));I(__builtin_isunordered(1.0f,a));
 L t[]={vn,vi,-vi,vz,-vz,1.0L,0x1p-16400L,-0x1p-16382L};
 for(int i=0;i<8;i++){L x=t[i];I(__builtin_isnan(x));I(__builtin_isinf(x)!=0);I(__builtin_isinf_sign(x));I(__builtin_isfinite(x));I(__builtin_isnormal(x));I(__builtin_signbit(x)!=0);I(__builtin_fpclassify(1,2,3,4,5,x));p(__builtin_fabsl(x));p(__builtin_copysignl(x,b));p(__builtin_copysignl(b,x));p(-x);}
 L k=1234567890123.75L; 
#define C(T) {T v=k;I(v);v=-1;p((L)v);v=99;p(v+k);v+=k/1e9;I(v);k=v;p(k);k=1234567890123.75L;}
 C(char)C(signed char)C(unsigned char)C(short)C(unsigned short)C(int)C(unsigned)C(long)C(unsigned long)C(long long)C(i128)C(u128)
 p((L)(((u128)-1)));p((L)(((i128)1<<126)+1));I((u128)1e38L>>64);I((i128)-1e37L>>64);
 struct S s={1,2.5L,7}; s=fs(s,a);p(s.l);I(s.c);I(s.i);s.l+=1;s.l++;p(s.l);p(fs(s,b).l);
 struct H2 h={a,b};h=fh(h,3,1.25L);p(h.a);p(h.b);
 struct H4 q={{1,2,3,4}};q=fh4(d,q,1,2,3,4,5);p(q.a[0]);p(q.a[1]);p(q.a[2]);p(q.a[3]);
 struct M m={a,d};p(fm(m).a);p(fm(m).b);
 p(many(1,1.1L,2.2L,3.3L,4,5.5L,6,7,8.8L,9.9L,10,11.11L));
 p(vf(3,1,2.0L,h,1.5,2,3.0L,h,2.5,3,4.0L,h,3.5));
 CL x=a+b*1.0iL,y=3-4.0iL,z; z=cm(x,y);p(__real__ z);p(__imag__ z);z=cdv(x,y);p(__real__ z);p(__imag__ z);z=ca(x,2);p(__real__ z);z=~z;p(__imag__ z);z=-z;p(__imag__ z);z*=2;p(__imag__ z);z++;p(__real__ z);I(z==x);I(z!=x);z=vz/vz;I(__real__ z==0);z+=x;_Complex double cd=y;z=cd;p(__real__ z);__real__ z=5;p(__real__ z);
 p(({L w=a;w+sf();}));I(side);p((sf(),b));p(pa[1]);p(*(pa+2));p(*pa++);pa[0]*=3;p(arr[1]);p(g1+=arr[1]);p(g1);
 L *pp=&a;*pp=9;p(a);p(*pp/7);L (*fp)(void)=sf;p(fp());
 {L v[3]={[1]=a,b};p(v[0]);p(v[2]);struct S *ps=&(struct S){1,a,2};p(ps->l);p((L){a});}
 {volatile L w=a;w;w=b;p(w);w+=2;p(w);} {static L sl=2.5L;p(sl++);p(sl);}
 {int n=3;L vla[n];vla[2]=a;p(vla[2]);} {const L cl=4.5L;p(cl*a);}
 switch((int)a){case 9:p(9);} for(L i=0;i<1;i+=0.25L)p(i); while(b<0){b+=1;p(b);} do{b-=1;}while(b>0);p(b);if(b)p(b);if(!b)p(a);
 {long double r=a;r+=1u;r-=1ul;r/=(short)3;p(r);unsigned char uc=200;uc+=r;I(uc);int ii=7;ii*=1.5L;I(ii);ii=5;ii/=2.5L;I(ii);float ff=1;ff+=0.1L;p(ff);double dd=1;dd*=0.1L;p(dd);}
 p(__builtin_fmal(a,b,1.0L));p(__builtin_fmaxl(a,b));p(__builtin_sqrtl(a));
 {void*q=0;I(q?1:0);} p(a>b?a:b);{enum{A,B}e=B;p(a*e);}{_Bool bb=vn;I(bb);}
 {struct{L l;}u;u.l=a;u.l-=1;p(u.l);union{L l;long w[2];}un={a};I(un.w[1]);} p((float)a);p((double)(a/3));p((L)(float)(a/3));
 return 0;}
