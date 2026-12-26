package main

import "testing"

// TestHalf compares the 16-bit floating types with gcc's: conversions from and
// to every type at the edges of the ranges and between two values, arithmetic,
// constants, calls, layout and the types of expressions. Left out is the sum
// of a _Float16 and a __bf16, where gcc 13 does not convert the __bf16 first.
func TestHalf(t *testing.T) {
	checkVectorProgram(t, halfProgram)
}

const halfProgram = `int printf(const char*,...); void *memcpy(void*,const void*,unsigned long);
#define N(x) _Generic(x, __fp16:"fp16", _Float16:"F16", float:"float", double:"double", int:"int", __bf16:"bf16", long double:"ld",default:"?")
__fp16 gf=1.1; _Float16 gh=65519.99, gi=70000, gs=3e-8, gt=2.98023223876953125e-8, gn=-0.0; __bf16 gb=3.14159265; __bf16 gbig=3.4e38,gsm=1e-40;
_Float16 ga[]={1,2.5,-3,__builtin_inff16(),__builtin_nanf16("0x12"),1.1f16,1e-5f16};
static void p(const char*n,const void*v,int s){unsigned long x=0;memcpy(&x,v,s);printf("%s %lx\n",n,x);}
#define P(e) do{__typeof__(e) v_=(e);p(#e " " ,&v_,sizeof v_);printf("%s\n",N(e));}while(0)
double ds[]={0,1,-1,1.0000001,65504,65519.999999,65520,1e10,-1e300,6e-8,3e-8,2.98023223876953125e-8,2.980232238769532e-8,1e-40,4.6e-41,1.7014118346046923e38,3.4028234e38,3.39e38,3.396e38,1.00390625,1.01171875,1.0039062500000001,1./0,-1./0,0./0,1e-300,-6.1e-5,6.103515625e-5};
long is[]={0,1,-1,2049,2051,65519,65520,-65535,257,259,1L<<60,(1L<<62)+(1L<<53)+1,-9223372036854775807L};
_Float16 h(_Float16 a,__fp16 b,__bf16 c,float d){ P(a);P(b);P(c);return a+b*d+c;}
struct S{_Float16 a,b;}; struct S sf(struct S s,_Float16 x){s.a+=x;s.b*=x;return s;}
struct B{__bf16 a;char c;}; 
__fp16 rf(__fp16 x){return x/3;} __bf16 rb(__bf16 x){return x/3;}
static void types(__fp16 f,_Float16 h,__bf16 b){
#define T(e) printf("%s: %s\n",#e,N((e)));
T(f+f)
T(h+h)
T(f+h)
T(f+1)
T(h+1)
T(h+1L)
T(h+1.0f)
T(h+1.0)
T(-f)
T(-h)
T(+f)
T(1?f:f)
T(1?h:h)
T(1?f:h)
T(1?b:b)
T(1?h:1)
T(1?f:1)
T(b+b)
T(-b)
T(b==b)
T(b+h)
T(b+f)
T(b+1)
T(1?b:h)
T(1?b:f)
T(f=h)
T(1.0f16)
T(1.5BF16)
T(__builtin_inff16())
}
int main(){
 types(1,2,3);
 P(gf);P(gh);P(gi);P(gs);P(gt);P(gn);P(gb);P(gbig);P(gsm);p("ga",ga,8);p("ga",ga+4,6);
 for(int i=0;i<sizeof ds/8;i++){P((_Float16)ds[i]);P((__fp16)ds[i]);P((__bf16)ds[i]);P((__bf16)(float)ds[i]);P((_Float16)(long double)ds[i]);P((__bf16)(long double)ds[i]);
   
  _Float16 a=ds[i]; for(int j=0;j<28;j+=3){_Float16 b=ds[j];__bf16 c=ds[i],d=ds[j];__fp16 e=ds[i],f=ds[j];
   if(a==a&&b==b){P(a/b);P(a+b);P(a*b);P(a-b);P(a<b);P(a==b);P(e*f);P(e/f);P(a+f);P(c+d);P(c*d);P(c/d);}}
  P(-a);P(a+1);P(a+1L);P(a+1.0f);P((double)a);P((double)(long double)a);P(!a);P((_Bool)a);
  if(ds[i]<9e18&&ds[i]>-9e18){P((int)a);P((long)a);P((unsigned char)(a<200&&a>0?a:0));P((long)(__int128)a);}}
 for(int i=0;i<13;i++){P((_Float16)is[i]);P((__fp16)is[i]);P((__bf16)(int)is[i]);P((_Float16)(__int128)is[i]);P((__bf16)(__int128)is[i]);P((_Float16)(unsigned)is[i]);P((_Float16)(unsigned long)is[i]);}
 P(h(1.5,2.5,3.5,4.5)); struct S s={1,2}; s=sf(s,3); P(s.a);P(s.b); P(rf(1));P(rb(1));
 _Float16 x=1; x++; P(x); x+=0.1; P(x); x-=1; P(x);__fp16 y=1;y++;--y;y*=1.1;P(y); P(x?x:y); P(1?y:y);
 printf("%f %f\n",(double)x,y); P(1.0f16);P(1.5BF16);P(0x1.ffep15F16);P(__builtin_isnan(x));P(__builtin_isnan((__bf16)ds[24]));P(__builtin_huge_valf16());P(__builtin_isnormal((_Float16)6e-8));P(__builtin_isfinite(gi));
 P(sizeof(struct S));P(sizeof(struct B));P(_Alignof(_Float16)); static _Float16 q=1.0/3; P(q); enum{E=(int)2.5f16};P(E);
}
`

// TestHalfQuad converts binary128 values that are near the middle between two
// values of a 16-bit type, where rounding to double first would go wrong.
func TestHalfQuad(t *testing.T) {
	requireInterop(t)
	defer func(old bool) { useQuad = old }(useQuad)
	useQuad = true
	checkVectorProgram(t, vectorPrelude+`
int main(void) {
	for (int i = 0; i < 20000; i++) {
		double d = (double)(rnd() % 4096 + 2048) * (i % 3 ? 1 : 1.0 / (1L << (i % 24)));
		if (i % 5 == 0) d *= 1.0 / (1L << 30);
		if (i % 7 == 0) d = -d;
		long double q = d;
		if (i & 1) q *= 1 + 0x1p-100L;
		if (i & 2) q *= 1 - 0x1p-90L;
		_Float16 h = q; __fp16 f = q; __bf16 b = q; long double back = h;
		add(&h, 2); add(&f, 2); add(&b, 2); add(&back, 16);
		b = q * 0x1p-131L; add(&b, 2);
		if (i % 100 == 0) show("round");
	}
	_Float16 h = 1.0L / 0; add(&h, 2);
	h = 65520.0L; add(&h, 2);
	h = 65519.9999999999999999999L; add(&h, 2);
	static __bf16 b[] = {3.3961e38L, 3.3960e38L, 1.00390625000000000000000000001L, 1.00390625L};
	add(b, 8);
	show("ends");
	return 0;
}
`)
}
