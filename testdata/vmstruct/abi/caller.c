// Generated: calls of the functions in callee.c.
#include <stdarg.h>
#include <string.h>
int printf(const char*,...);
static unsigned hash(void*p,int n){unsigned char*q=p;unsigned h=1;while(n--)h=h*31+*q++;return h;}
static void fill(void*p,int n,int s){unsigned char*q=p;while(n--)*q++=s+=7;}
long f0(int n, ...);
static void c0(int n){ struct S { short a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f0(n, (int)856, (__int128)400, (__int128)444, (__int128)623, s[0], s[1], s[2], (int)781, (int)786, (double)3); printf("0 %ld %u\n",r,hash(s,sizeof s)); }
long f1();
static void c1(int n){ struct S { long a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f1(n, (int)783, (long)449, (int)962, (int)508, (int)567, (int)239, (__int128)354, (double)237, (__int128)694, s[0], s[1], s[2]); printf("1 %ld %u\n",r,hash(s,sizeof s)); }
long f2(int n, ...);
static void c2(int n){ struct S { short a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f2(n, s[0], s[1]); printf("2 %ld %u\n",r,hash(s,sizeof s)); }
long f3();
static void c3(int n){ union S { int a[n]; long k; }; union S s[3]; fill(s,sizeof s,n); long r=f3(n, (__int128)720, (double)795, (long)691, (long)756, (__int128)384, (__int128)89, (int)450, (__int128)680, s[0], (double)521, (int)111, (double)798); printf("3 %ld %u\n",r,hash(s,sizeof s)); }
long f4();
static void c4(int n){ struct S { short a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f4(n, (__int128)790, (int)205, (__int128)553, (int)943, (long)881, s[0], s[1], s[2], (int)562, (int)238, (int)415); printf("4 %ld %u\n",r,hash(s,sizeof s)); }
long f5();
static void c5(int n){ struct S { __int128 a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f5(n, (long)366, (int)425, (__int128)355, (double)2, (double)552, (__int128)554, (int)639, s[0], s[1], (int)806, (double)628); printf("5 %ld %u\n",r,hash(s,sizeof s)); }
long f6(int n, ...);
static void c6(int n){ struct S { int a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f6(n, (double)18, (double)464, (int)15, s[0], s[1], s[2], (int)773, (int)774); printf("6 %ld %u\n",r,hash(s,sizeof s)); }
long f7();
static void c7(int n){ struct S { int a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f7(n, (double)117, (long)25, (long)320, (int)396, (double)352, (double)432, (long)816, (double)193, (long)265, s[0], s[1], s[2], (double)112, (double)260); printf("7 %ld %u\n",r,hash(s,sizeof s)); }
long f8();
static void c8(int n){ struct S { __int128 a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f8(n, s[0]); printf("8 %ld %u\n",r,hash(s,sizeof s)); }
long f9();
static void c9(int n){ struct S { char a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f9(n, (__int128)897, (double)49, (__int128)314, (double)73, (int)880, (__int128)79, (long)318, s[0], s[1], s[2], (int)940, (double)962, (int)306); printf("9 %ld %u\n",r,hash(s,sizeof s)); }
long f10(int n, ...);
static void c10(int n){ struct S { short a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f10(n, (int)889, (int)891, s[0], s[1], s[2], (double)998); printf("10 %ld %u\n",r,hash(s,sizeof s)); }
long f11();
static void c11(int n){ struct S { __int128 a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f11(n, (long)400, (int)304, (double)517, s[0], s[1], s[2], (int)512, (double)18, (int)334); printf("11 %ld %u\n",r,hash(s,sizeof s)); }
long f12();
static void c12(int n){ struct S { __int128 a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f12(n, s[0], (double)577); printf("12 %ld %u\n",r,hash(s,sizeof s)); }
long f13();
static void c13(int n){ struct S { short a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f13(n, (int)87, (__int128)137, (long)174, (__int128)171, s[0], s[1], s[2], (int)933); printf("13 %ld %u\n",r,hash(s,sizeof s)); }
long f14();
static void c14(int n){ struct S { __int128 a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f14(n, (long)417, (long)75, (long)390, (long)887, (int)808, (long)151, (double)849, (__int128)129, (double)350, s[0], s[1], s[2]); printf("14 %ld %u\n",r,hash(s,sizeof s)); }
long f15();
static void c15(int n){ struct S { char a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f15(n, (double)374, s[0], s[1], s[2]); printf("15 %ld %u\n",r,hash(s,sizeof s)); }
long f16();
static void c16(int n){ struct S { int a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f16(n, (long)809, (int)41, (int)193, (long)246, (int)805, (int)601, (int)432, s[0], s[1]); printf("16 %ld %u\n",r,hash(s,sizeof s)); }
long f17();
static void c17(int n){ union S { short a[n]; char c; }; union S s[3]; fill(s,sizeof s,n); long r=f17(n, (double)213, (int)668, (__int128)326, s[0], s[1], (double)41, (double)28); printf("17 %ld %u\n",r,hash(s,sizeof s)); }
long f18();
static void c18(int n){ struct S { char a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f18(n, (long)266, (__int128)188, (__int128)555, (long)213, (__int128)315, (int)204, (int)253, (long)370, (__int128)84, s[0], (int)840, (double)288); printf("18 %ld %u\n",r,hash(s,sizeof s)); }
long f19(int n, ...);
static void c19(int n){ struct S { char a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f19(n, (long)812, s[0], (double)868, (int)593, (double)915); printf("19 %ld %u\n",r,hash(s,sizeof s)); }
long f20();
static void c20(int n){ struct S { int a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f20(n, (int)23, (double)651, (double)11, (int)298, (double)769, (__int128)812, (int)368, (long)506, s[0], s[1], s[2]); printf("20 %ld %u\n",r,hash(s,sizeof s)); }
long f21();
static void c21(int n){ struct S { long a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f21(n, (long)145, s[0], (int)842); printf("21 %ld %u\n",r,hash(s,sizeof s)); }
long f22();
static void c22(int n){ struct S { int a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f22(n, (double)841, (double)925, s[0], s[1], s[2]); printf("22 %ld %u\n",r,hash(s,sizeof s)); }
long f23();
static void c23(int n){ struct S { __int128 a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f23(n, (long)684, (__int128)254, s[0], s[1], s[2], (int)259); printf("23 %ld %u\n",r,hash(s,sizeof s)); }
long f24();
static void c24(int n){ struct S { char a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f24(n, (long)956, (__int128)427, (__int128)1000, (int)585, (__int128)20, (long)64, s[0], (double)709, (int)364); printf("24 %ld %u\n",r,hash(s,sizeof s)); }
long f25();
static void c25(int n){ union S { __int128 a[n]; char c; }; union S s[3]; fill(s,sizeof s,n); long r=f25(n, (long)182, (long)542, s[0], s[1], (int)325, (int)513, (int)915); printf("25 %ld %u\n",r,hash(s,sizeof s)); }
long f26(int n, ...);
static void c26(int n){ struct S { long a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f26(n, (long)74, (__int128)782, (__int128)524, s[0], (double)661, (double)899, (int)378); printf("26 %ld %u\n",r,hash(s,sizeof s)); }
long f27(int n, ...);
static void c27(int n){ struct S { short a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f27(n, (long)257, (long)437, (long)223, (double)965, s[0], s[1], s[2], (int)584, (int)737, (double)776); printf("27 %ld %u\n",r,hash(s,sizeof s)); }
long f28(int n, ...);
static void c28(int n){ struct S { char a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f28(n, (__int128)935, (double)86, (int)983, (int)999, (long)143, s[0], s[1], s[2]); printf("28 %ld %u\n",r,hash(s,sizeof s)); }
long f29();
static void c29(int n){ struct S { __int128 a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f29(n, (double)419, (__int128)932, (__int128)121, (__int128)677, (double)303, (long)285, (__int128)255, s[0], (int)388, (int)768, (double)573); printf("29 %ld %u\n",r,hash(s,sizeof s)); }
long f30();
static void c30(int n){ struct S { char a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f30(n, (int)829, (int)876, (double)997, (long)173, (double)559, (double)366, (long)503, (double)431, (double)877, s[0], s[1], (double)125, (double)788); printf("30 %ld %u\n",r,hash(s,sizeof s)); }
long f31();
static void c31(int n){ struct S { short a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f31(n, (long)989, (int)691, (int)780, s[0]); printf("31 %ld %u\n",r,hash(s,sizeof s)); }
long f32();
static void c32(int n){ union S { short a[n]; long k; }; union S s[3]; fill(s,sizeof s,n); long r=f32(n, (long)387, (__int128)392, (long)209, (long)571, (int)4, (int)285, (__int128)651, (__int128)613, (long)740, s[0], s[1], (double)903, (double)757, (int)850); printf("32 %ld %u\n",r,hash(s,sizeof s)); }
long f33();
static void c33(int n){ union S { __int128 a[n]; int v[n]; }; union S s[3]; fill(s,sizeof s,n); long r=f33(n, (__int128)254, (long)656, (double)991, (__int128)665, (double)298, (long)645, (int)22, (__int128)417, (__int128)739, s[0], s[1], (int)645, (double)160); printf("33 %ld %u\n",r,hash(s,sizeof s)); }
long f34(int n, ...);
static void c34(int n){ struct S { long a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f34(n, (int)853, s[0], s[1], (double)266, (double)497); printf("34 %ld %u\n",r,hash(s,sizeof s)); }
long f35();
static void c35(int n){ struct S { short a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f35(n, (int)412, (__int128)652, (int)706, (long)283, s[0], (int)620, (int)312, (int)214); printf("35 %ld %u\n",r,hash(s,sizeof s)); }
long f36(int n, ...);
static void c36(int n){ struct S { __int128 a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f36(n, (int)669, (int)753, (long)731, (__int128)835, s[0], s[1], s[2]); printf("36 %ld %u\n",r,hash(s,sizeof s)); }
long f37();
static void c37(int n){ struct S { __int128 a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f37(n, (__int128)890, (double)638, (__int128)413, (long)325, (long)951, (double)443, s[0], s[1], (int)956); printf("37 %ld %u\n",r,hash(s,sizeof s)); }
long f38();
static void c38(int n){ struct S { short a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f38(n, (double)142, s[0], s[1], s[2], (int)798, (double)142, (double)916); printf("38 %ld %u\n",r,hash(s,sizeof s)); }
long f39(int n, ...);
static void c39(int n){ struct S { long a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f39(n, (int)330, (double)505, (long)951, s[0]); printf("39 %ld %u\n",r,hash(s,sizeof s)); }
long f40();
static void c40(int n){ struct S { char a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f40(n, s[0], s[1], s[2]); printf("40 %ld %u\n",r,hash(s,sizeof s)); }
long f41();
static void c41(int n){ struct S { short a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f41(n, (__int128)242, (long)840, (long)291, (int)474, (double)561, (int)594, (double)399, (__int128)217, s[0], (double)463, (double)733, (int)265); printf("41 %ld %u\n",r,hash(s,sizeof s)); }
long f42();
static void c42(int n){ struct S { int a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f42(n, (int)410, (int)164, (int)902, s[0], (double)845, (double)777, (double)662); printf("42 %ld %u\n",r,hash(s,sizeof s)); }
long f43();
static void c43(int n){ struct S { short a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f43(n, s[0], s[1], (int)261); printf("43 %ld %u\n",r,hash(s,sizeof s)); }
long f44();
static void c44(int n){ union S { short a[n]; long k; }; union S s[3]; fill(s,sizeof s,n); long r=f44(n, s[0]); printf("44 %ld %u\n",r,hash(s,sizeof s)); }
long f45();
static void c45(int n){ union S { short a[n]; long k; }; union S s[3]; fill(s,sizeof s,n); long r=f45(n, (__int128)134, s[0], (int)763); printf("45 %ld %u\n",r,hash(s,sizeof s)); }
long f46();
static void c46(int n){ struct S { int a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f46(n, (__int128)715, (long)574, (long)654, (long)535, (double)993, (double)63, (int)927, s[0], s[1], s[2], (double)362); printf("46 %ld %u\n",r,hash(s,sizeof s)); }
long f47();
static void c47(int n){ struct S { __int128 a[n]; char c; }; struct S s[3]; fill(s,sizeof s,n); long r=f47(n, (__int128)55, (int)653, (long)94, (int)935, (long)833, (double)526, (int)481, (double)514, s[0], (double)380); printf("47 %ld %u\n",r,hash(s,sizeof s)); }
long f48();
static void c48(int n){ struct S { char a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f48(n, (int)921, (__int128)904, s[0], s[1], s[2], (double)457); printf("48 %ld %u\n",r,hash(s,sizeof s)); }
long f49();
static void c49(int n){ struct S { char a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f49(n, (long)881, s[0], s[1]); printf("49 %ld %u\n",r,hash(s,sizeof s)); }
long f50();
static void c50(int n){ union S { long a[n]; long k; }; union S s[3]; fill(s,sizeof s,n); long r=f50(n, (double)522, (long)803, (__int128)401, (int)980, (long)918, s[0], (int)599, (int)493, (double)108); printf("50 %ld %u\n",r,hash(s,sizeof s)); }
long f51(int n, ...);
static void c51(int n){ struct S { short a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f51(n, (int)835, (long)819, (double)667, (double)547, (long)322, (__int128)428, (long)306, (int)327, s[0], s[1], (int)362, (int)280); printf("51 %ld %u\n",r,hash(s,sizeof s)); }
long f52();
static void c52(int n){ struct S { int a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f52(n, (int)821, (double)58, (long)138, (long)50, (long)537, (int)504, (__int128)590, (long)874, s[0], s[1], (double)258, (double)803, (int)252); printf("52 %ld %u\n",r,hash(s,sizeof s)); }
long f53();
static void c53(int n){ struct S { __int128 a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f53(n, (__int128)577, (long)137, (__int128)929, (long)116, (double)190, s[0], (double)785); printf("53 %ld %u\n",r,hash(s,sizeof s)); }
long f54(int n, ...);
static void c54(int n){ struct S { long a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f54(n, (long)69, s[0], s[1], s[2]); printf("54 %ld %u\n",r,hash(s,sizeof s)); }
long f55(int n, ...);
static void c55(int n){ struct S { __int128 a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f55(n, (double)377, s[0], s[1], s[2], (double)922); printf("55 %ld %u\n",r,hash(s,sizeof s)); }
long f56();
static void c56(int n){ struct S { long a[n]; long k; }; struct S s[3]; fill(s,sizeof s,n); long r=f56(n, (double)834, (__int128)861, (double)1000, s[0], s[1], (double)263, (int)418, (double)207); printf("56 %ld %u\n",r,hash(s,sizeof s)); }
long f57();
static void c57(int n){ struct S { char a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f57(n, (__int128)525, (int)909, (__int128)765, (__int128)324, (int)995, (long)796, (__int128)557, (int)661, s[0], (int)586, (int)565); printf("57 %ld %u\n",r,hash(s,sizeof s)); }
long f58();
static void c58(int n){ struct S { int a[n]; int v[n]; }; struct S s[3]; fill(s,sizeof s,n); long r=f58(n, (long)412, (__int128)289, (long)959, (double)675, (__int128)917, (double)770, (double)686, (long)19, (int)921, s[0], s[1]); printf("58 %ld %u\n",r,hash(s,sizeof s)); }
long f59(int n, ...);
static void c59(int n){ struct S { char a[n];  }; struct S s[3]; fill(s,sizeof s,n); long r=f59(n, (long)152, (__int128)19, (long)177, (long)834, (__int128)267, (long)377, s[0], s[1], (int)879, (double)131, (double)604); printf("59 %ld %u\n",r,hash(s,sizeof s)); }
int main(void){
c0(1);c0(2);c0(3);c0(5);c0(8);c0(13);c0(40);
c1(1);c1(2);c1(3);c1(5);c1(8);c1(13);c1(40);
c2(1);c2(2);c2(3);c2(5);c2(8);c2(13);c2(40);
c3(1);c3(2);c3(3);c3(5);c3(8);c3(13);c3(40);
c4(1);c4(2);c4(3);c4(5);c4(8);c4(13);c4(40);
c5(1);c5(2);c5(3);c5(5);c5(8);c5(13);c5(40);
c6(1);c6(2);c6(3);c6(5);c6(8);c6(13);c6(40);
c7(1);c7(2);c7(3);c7(5);c7(8);c7(13);c7(40);
c8(1);c8(2);c8(3);c8(5);c8(8);c8(13);c8(40);
c9(1);c9(2);c9(3);c9(5);c9(8);c9(13);c9(40);
c10(1);c10(2);c10(3);c10(5);c10(8);c10(13);c10(40);
c11(1);c11(2);c11(3);c11(5);c11(8);c11(13);c11(40);
c12(1);c12(2);c12(3);c12(5);c12(8);c12(13);c12(40);
c13(1);c13(2);c13(3);c13(5);c13(8);c13(13);c13(40);
c14(1);c14(2);c14(3);c14(5);c14(8);c14(13);c14(40);
c15(1);c15(2);c15(3);c15(5);c15(8);c15(13);c15(40);
c16(1);c16(2);c16(3);c16(5);c16(8);c16(13);c16(40);
c17(1);c17(2);c17(3);c17(5);c17(8);c17(13);c17(40);
c18(1);c18(2);c18(3);c18(5);c18(8);c18(13);c18(40);
c19(1);c19(2);c19(3);c19(5);c19(8);c19(13);c19(40);
c20(1);c20(2);c20(3);c20(5);c20(8);c20(13);c20(40);
c21(1);c21(2);c21(3);c21(5);c21(8);c21(13);c21(40);
c22(1);c22(2);c22(3);c22(5);c22(8);c22(13);c22(40);
c23(1);c23(2);c23(3);c23(5);c23(8);c23(13);c23(40);
c24(1);c24(2);c24(3);c24(5);c24(8);c24(13);c24(40);
c25(1);c25(2);c25(3);c25(5);c25(8);c25(13);c25(40);
c26(1);c26(2);c26(3);c26(5);c26(8);c26(13);c26(40);
c27(1);c27(2);c27(3);c27(5);c27(8);c27(13);c27(40);
c28(1);c28(2);c28(3);c28(5);c28(8);c28(13);c28(40);
c29(1);c29(2);c29(3);c29(5);c29(8);c29(13);c29(40);
c30(1);c30(2);c30(3);c30(5);c30(8);c30(13);c30(40);
c31(1);c31(2);c31(3);c31(5);c31(8);c31(13);c31(40);
c32(1);c32(2);c32(3);c32(5);c32(8);c32(13);c32(40);
c33(1);c33(2);c33(3);c33(5);c33(8);c33(13);c33(40);
c34(1);c34(2);c34(3);c34(5);c34(8);c34(13);c34(40);
c35(1);c35(2);c35(3);c35(5);c35(8);c35(13);c35(40);
c36(1);c36(2);c36(3);c36(5);c36(8);c36(13);c36(40);
c37(1);c37(2);c37(3);c37(5);c37(8);c37(13);c37(40);
c38(1);c38(2);c38(3);c38(5);c38(8);c38(13);c38(40);
c39(1);c39(2);c39(3);c39(5);c39(8);c39(13);c39(40);
c40(1);c40(2);c40(3);c40(5);c40(8);c40(13);c40(40);
c41(1);c41(2);c41(3);c41(5);c41(8);c41(13);c41(40);
c42(1);c42(2);c42(3);c42(5);c42(8);c42(13);c42(40);
c43(1);c43(2);c43(3);c43(5);c43(8);c43(13);c43(40);
c44(1);c44(2);c44(3);c44(5);c44(8);c44(13);c44(40);
c45(1);c45(2);c45(3);c45(5);c45(8);c45(13);c45(40);
c46(1);c46(2);c46(3);c46(5);c46(8);c46(13);c46(40);
c47(1);c47(2);c47(3);c47(5);c47(8);c47(13);c47(40);
c48(1);c48(2);c48(3);c48(5);c48(8);c48(13);c48(40);
c49(1);c49(2);c49(3);c49(5);c49(8);c49(13);c49(40);
c50(1);c50(2);c50(3);c50(5);c50(8);c50(13);c50(40);
c51(1);c51(2);c51(3);c51(5);c51(8);c51(13);c51(40);
c52(1);c52(2);c52(3);c52(5);c52(8);c52(13);c52(40);
c53(1);c53(2);c53(3);c53(5);c53(8);c53(13);c53(40);
c54(1);c54(2);c54(3);c54(5);c54(8);c54(13);c54(40);
c55(1);c55(2);c55(3);c55(5);c55(8);c55(13);c55(40);
c56(1);c56(2);c56(3);c56(5);c56(8);c56(13);c56(40);
c57(1);c57(2);c57(3);c57(5);c57(8);c57(13);c57(40);
c58(1);c58(2);c58(3);c58(5);c58(8);c58(13);c58(40);
c59(1);c59(2);c59(3);c59(5);c59(8);c59(13);c59(40);
return 0;}
