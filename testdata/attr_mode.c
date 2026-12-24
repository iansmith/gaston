/* __attribute__((mode(M))): the declared type says whether the result is an
   integer, a floating or a complex type and whether it is signed, and the
   mode M gives its width. Each row of the matrix has, for a typedef, the size,
   the alignment, whether (T)-1 < 0 and the type _Generic selects; then the
   same for a variable declared with the mode, the size of a struct member
   and its offset after a char, and the size of a parameter. The attribute is
   written after the declarator in the typedef and the variable, among the
   specifiers in the member and the parameter, and with __mode__ in the
   variable. */
int printf(const char *, ...);
#define M(m) __attribute__((mode(m)))
#define MM(m) __attribute__((__mode__(m)))
#define NAME(x) _Generic((x), char: "char", signed char: "signed char", unsigned char: "unsigned char", \
	short: "short", unsigned short: "unsigned short", int: "int", unsigned: "unsigned", long: "long", \
	unsigned long: "unsigned long", long long: "long long", unsigned long long: "unsigned long long", \
	__int128: "__int128", unsigned __int128: "unsigned __int128", float: "float", double: "double", \
	long double: "long double", _Complex float: "complex float", _Complex double: "complex double", \
	_Complex long double: "complex long double", _Complex signed char: "complex signed char", \
	_Complex unsigned char: "complex unsigned char", _Complex short: "complex short", \
	_Complex unsigned short: "complex unsigned short", _Complex int: "complex int", \
	_Complex unsigned: "complex unsigned", _Complex long: "complex long", \
	_Complex unsigned long: "complex unsigned long", _Complex __int128: "complex __int128", \
	_Complex unsigned __int128: "complex unsigned __int128", default: "other")
#define OFF(T, m) ((int)((char *)&((T *)0)->m - (char *)0))
#define ROW(id, base, m) do { typedef base T M(m); base v MM(m); struct mem { char c; base M(m) x; }; \
	printf("%-18s %-20s %2d %2d %d %-18s| %2d %2d %s | %2d at %2d | %2d\n", #base, #m, (int)sizeof(T), (int)_Alignof(T), \
		(T)-1 < (T)0, NAME((T)0), (int)sizeof v, (int)_Alignof(v), NAME(v), (int)sizeof(((struct mem *)0)->x), \
		OFF(struct mem, x), par##id(0)); } while (0)
/* Complex types are not ordered: no sign column. */
#define CROW(id, base, m) do { typedef base T M(m); base v MM(m); struct mem { char c; base M(m) x; }; \
	printf("%-18s %-20s %2d %2d %-26s| %2d %2d %s | %2d at %2d | %2d\n", #base, #m, (int)sizeof(T), (int)_Alignof(T), \
		NAME((T)0), (int)sizeof v, (int)_Alignof(v), NAME(v), (int)sizeof(((struct mem *)0)->x), \
		OFF(struct mem, x), par##id(0)); } while (0)
static int par0(int M(QI) p) { return sizeof p; }
static int par1(int M(HI) p) { return sizeof p; }
static int par2(int M(SI) p) { return sizeof p; }
static int par3(int M(DI) p) { return sizeof p; }
static int par4(int M(TI) p) { return sizeof p; }
static int par5(int M(byte) p) { return sizeof p; }
static int par6(int M(word) p) { return sizeof p; }
static int par7(int M(pointer) p) { return sizeof p; }
static int par8(int M(unwind_word) p) { return sizeof p; }
static int par9(int M(libgcc_cmp_return) p) { return sizeof p; }
static int par10(int M(libgcc_shift_count) p) { return sizeof p; }
static int par11(int M(__QI__) p) { return sizeof p; }
static int par12(int M(__HI__) p) { return sizeof p; }
static int par13(int M(__SI__) p) { return sizeof p; }
static int par14(int M(__DI__) p) { return sizeof p; }
static int par15(int M(__TI__) p) { return sizeof p; }
static int par16(int M(__byte__) p) { return sizeof p; }
static int par17(int M(__word__) p) { return sizeof p; }
static int par18(int M(__pointer__) p) { return sizeof p; }
static int par19(int M(__unwind_word__) p) { return sizeof p; }
static int par20(unsigned M(QI) p) { return sizeof p; }
static int par21(unsigned M(HI) p) { return sizeof p; }
static int par22(unsigned M(SI) p) { return sizeof p; }
static int par23(unsigned M(DI) p) { return sizeof p; }
static int par24(unsigned M(TI) p) { return sizeof p; }
static int par25(unsigned M(byte) p) { return sizeof p; }
static int par26(unsigned M(word) p) { return sizeof p; }
static int par27(unsigned M(pointer) p) { return sizeof p; }
static int par28(unsigned M(unwind_word) p) { return sizeof p; }
static int par29(unsigned M(libgcc_cmp_return) p) { return sizeof p; }
static int par30(unsigned M(libgcc_shift_count) p) { return sizeof p; }
static int par31(unsigned M(__QI__) p) { return sizeof p; }
static int par32(unsigned M(__HI__) p) { return sizeof p; }
static int par33(unsigned M(__SI__) p) { return sizeof p; }
static int par34(unsigned M(__DI__) p) { return sizeof p; }
static int par35(unsigned M(__TI__) p) { return sizeof p; }
static int par36(unsigned M(__byte__) p) { return sizeof p; }
static int par37(unsigned M(__word__) p) { return sizeof p; }
static int par38(unsigned M(__pointer__) p) { return sizeof p; }
static int par39(unsigned M(__unwind_word__) p) { return sizeof p; }
static int par40(char M(QI) p) { return sizeof p; }
static int par41(char M(HI) p) { return sizeof p; }
static int par42(char M(SI) p) { return sizeof p; }
static int par43(char M(DI) p) { return sizeof p; }
static int par44(char M(TI) p) { return sizeof p; }
static int par45(char M(byte) p) { return sizeof p; }
static int par46(char M(word) p) { return sizeof p; }
static int par47(char M(pointer) p) { return sizeof p; }
static int par48(char M(unwind_word) p) { return sizeof p; }
static int par49(char M(libgcc_cmp_return) p) { return sizeof p; }
static int par50(char M(libgcc_shift_count) p) { return sizeof p; }
static int par51(char M(__QI__) p) { return sizeof p; }
static int par52(char M(__HI__) p) { return sizeof p; }
static int par53(char M(__SI__) p) { return sizeof p; }
static int par54(char M(__DI__) p) { return sizeof p; }
static int par55(char M(__TI__) p) { return sizeof p; }
static int par56(char M(__byte__) p) { return sizeof p; }
static int par57(char M(__word__) p) { return sizeof p; }
static int par58(char M(__pointer__) p) { return sizeof p; }
static int par59(char M(__unwind_word__) p) { return sizeof p; }
static int par60(signed char M(QI) p) { return sizeof p; }
static int par61(signed char M(HI) p) { return sizeof p; }
static int par62(signed char M(SI) p) { return sizeof p; }
static int par63(signed char M(DI) p) { return sizeof p; }
static int par64(signed char M(TI) p) { return sizeof p; }
static int par65(signed char M(byte) p) { return sizeof p; }
static int par66(signed char M(word) p) { return sizeof p; }
static int par67(signed char M(pointer) p) { return sizeof p; }
static int par68(signed char M(unwind_word) p) { return sizeof p; }
static int par69(signed char M(libgcc_cmp_return) p) { return sizeof p; }
static int par70(signed char M(libgcc_shift_count) p) { return sizeof p; }
static int par71(signed char M(__QI__) p) { return sizeof p; }
static int par72(signed char M(__HI__) p) { return sizeof p; }
static int par73(signed char M(__SI__) p) { return sizeof p; }
static int par74(signed char M(__DI__) p) { return sizeof p; }
static int par75(signed char M(__TI__) p) { return sizeof p; }
static int par76(signed char M(__byte__) p) { return sizeof p; }
static int par77(signed char M(__word__) p) { return sizeof p; }
static int par78(signed char M(__pointer__) p) { return sizeof p; }
static int par79(signed char M(__unwind_word__) p) { return sizeof p; }
static int par80(long M(QI) p) { return sizeof p; }
static int par81(long M(HI) p) { return sizeof p; }
static int par82(long M(SI) p) { return sizeof p; }
static int par83(long M(DI) p) { return sizeof p; }
static int par84(long M(TI) p) { return sizeof p; }
static int par85(long M(byte) p) { return sizeof p; }
static int par86(long M(word) p) { return sizeof p; }
static int par87(long M(pointer) p) { return sizeof p; }
static int par88(long M(unwind_word) p) { return sizeof p; }
static int par89(long M(libgcc_cmp_return) p) { return sizeof p; }
static int par90(long M(libgcc_shift_count) p) { return sizeof p; }
static int par91(long M(__QI__) p) { return sizeof p; }
static int par92(long M(__HI__) p) { return sizeof p; }
static int par93(long M(__SI__) p) { return sizeof p; }
static int par94(long M(__DI__) p) { return sizeof p; }
static int par95(long M(__TI__) p) { return sizeof p; }
static int par96(long M(__byte__) p) { return sizeof p; }
static int par97(long M(__word__) p) { return sizeof p; }
static int par98(long M(__pointer__) p) { return sizeof p; }
static int par99(long M(__unwind_word__) p) { return sizeof p; }
static int par100(unsigned long long M(QI) p) { return sizeof p; }
static int par101(unsigned long long M(HI) p) { return sizeof p; }
static int par102(unsigned long long M(SI) p) { return sizeof p; }
static int par103(unsigned long long M(DI) p) { return sizeof p; }
static int par104(unsigned long long M(TI) p) { return sizeof p; }
static int par105(unsigned long long M(byte) p) { return sizeof p; }
static int par106(unsigned long long M(word) p) { return sizeof p; }
static int par107(unsigned long long M(pointer) p) { return sizeof p; }
static int par108(unsigned long long M(unwind_word) p) { return sizeof p; }
static int par109(unsigned long long M(libgcc_cmp_return) p) { return sizeof p; }
static int par110(unsigned long long M(libgcc_shift_count) p) { return sizeof p; }
static int par111(unsigned long long M(__QI__) p) { return sizeof p; }
static int par112(unsigned long long M(__HI__) p) { return sizeof p; }
static int par113(unsigned long long M(__SI__) p) { return sizeof p; }
static int par114(unsigned long long M(__DI__) p) { return sizeof p; }
static int par115(unsigned long long M(__TI__) p) { return sizeof p; }
static int par116(unsigned long long M(__byte__) p) { return sizeof p; }
static int par117(unsigned long long M(__word__) p) { return sizeof p; }
static int par118(unsigned long long M(__pointer__) p) { return sizeof p; }
static int par119(unsigned long long M(__unwind_word__) p) { return sizeof p; }
static int par120(short M(QI) p) { return sizeof p; }
static int par121(short M(HI) p) { return sizeof p; }
static int par122(short M(SI) p) { return sizeof p; }
static int par123(short M(DI) p) { return sizeof p; }
static int par124(short M(TI) p) { return sizeof p; }
static int par125(short M(byte) p) { return sizeof p; }
static int par126(short M(word) p) { return sizeof p; }
static int par127(short M(pointer) p) { return sizeof p; }
static int par128(short M(unwind_word) p) { return sizeof p; }
static int par129(short M(libgcc_cmp_return) p) { return sizeof p; }
static int par130(short M(libgcc_shift_count) p) { return sizeof p; }
static int par131(short M(__QI__) p) { return sizeof p; }
static int par132(short M(__HI__) p) { return sizeof p; }
static int par133(short M(__SI__) p) { return sizeof p; }
static int par134(short M(__DI__) p) { return sizeof p; }
static int par135(short M(__TI__) p) { return sizeof p; }
static int par136(short M(__byte__) p) { return sizeof p; }
static int par137(short M(__word__) p) { return sizeof p; }
static int par138(short M(__pointer__) p) { return sizeof p; }
static int par139(short M(__unwind_word__) p) { return sizeof p; }
static int par140(unsigned M(QI) p) { return sizeof p; }
static int par141(unsigned M(HI) p) { return sizeof p; }
static int par142(unsigned M(SI) p) { return sizeof p; }
static int par143(unsigned M(DI) p) { return sizeof p; }
static int par144(unsigned M(TI) p) { return sizeof p; }
static int par145(unsigned M(byte) p) { return sizeof p; }
static int par146(unsigned M(word) p) { return sizeof p; }
static int par147(unsigned M(pointer) p) { return sizeof p; }
static int par148(unsigned M(unwind_word) p) { return sizeof p; }
static int par149(unsigned M(libgcc_cmp_return) p) { return sizeof p; }
static int par150(unsigned M(libgcc_shift_count) p) { return sizeof p; }
static int par151(unsigned M(__QI__) p) { return sizeof p; }
static int par152(unsigned M(__HI__) p) { return sizeof p; }
static int par153(unsigned M(__SI__) p) { return sizeof p; }
static int par154(unsigned M(__DI__) p) { return sizeof p; }
static int par155(unsigned M(__TI__) p) { return sizeof p; }
static int par156(unsigned M(__byte__) p) { return sizeof p; }
static int par157(unsigned M(__word__) p) { return sizeof p; }
static int par158(unsigned M(__pointer__) p) { return sizeof p; }
static int par159(unsigned M(__unwind_word__) p) { return sizeof p; }
static int par160(float M(SF) p) { return sizeof p; }
static int par161(float M(DF) p) { return sizeof p; }
static int par162(float M(TF) p) { return sizeof p; }
static int par163(float M(__SF__) p) { return sizeof p; }
static int par164(float M(__DF__) p) { return sizeof p; }
static int par165(float M(__TF__) p) { return sizeof p; }
static int par166(double M(SF) p) { return sizeof p; }
static int par167(double M(DF) p) { return sizeof p; }
static int par168(double M(TF) p) { return sizeof p; }
static int par169(double M(__SF__) p) { return sizeof p; }
static int par170(double M(__DF__) p) { return sizeof p; }
static int par171(double M(__TF__) p) { return sizeof p; }
static int par172(long double M(SF) p) { return sizeof p; }
static int par173(long double M(DF) p) { return sizeof p; }
static int par174(long double M(TF) p) { return sizeof p; }
static int par175(long double M(__SF__) p) { return sizeof p; }
static int par176(long double M(__DF__) p) { return sizeof p; }
static int par177(long double M(__TF__) p) { return sizeof p; }
static int par178(_Complex float M(SC) p) { return sizeof p; }
static int par179(_Complex float M(DC) p) { return sizeof p; }
static int par180(_Complex float M(TC) p) { return sizeof p; }
static int par181(_Complex float M(__SC__) p) { return sizeof p; }
static int par182(_Complex float M(CQI) p) { return sizeof p; }
static int par183(_Complex float M(CHI) p) { return sizeof p; }
static int par184(_Complex float M(CSI) p) { return sizeof p; }
static int par185(_Complex float M(CDI) p) { return sizeof p; }
static int par186(_Complex float M(CTI) p) { return sizeof p; }
static int par187(_Complex float M(__CQI__) p) { return sizeof p; }
static int par188(_Complex double M(SC) p) { return sizeof p; }
static int par189(_Complex double M(DC) p) { return sizeof p; }
static int par190(_Complex double M(TC) p) { return sizeof p; }
static int par191(_Complex double M(__SC__) p) { return sizeof p; }
static int par192(_Complex double M(CQI) p) { return sizeof p; }
static int par193(_Complex double M(CHI) p) { return sizeof p; }
static int par194(_Complex double M(CSI) p) { return sizeof p; }
static int par195(_Complex double M(CDI) p) { return sizeof p; }
static int par196(_Complex double M(CTI) p) { return sizeof p; }
static int par197(_Complex double M(__CQI__) p) { return sizeof p; }
static int par198(_Complex long double M(SC) p) { return sizeof p; }
static int par199(_Complex long double M(DC) p) { return sizeof p; }
static int par200(_Complex long double M(TC) p) { return sizeof p; }
static int par201(_Complex long double M(__SC__) p) { return sizeof p; }
static int par202(_Complex long double M(CQI) p) { return sizeof p; }
static int par203(_Complex long double M(CHI) p) { return sizeof p; }
static int par204(_Complex long double M(CSI) p) { return sizeof p; }
static int par205(_Complex long double M(CDI) p) { return sizeof p; }
static int par206(_Complex long double M(CTI) p) { return sizeof p; }
static int par207(_Complex long double M(__CQI__) p) { return sizeof p; }
static int par208(_Complex int M(SC) p) { return sizeof p; }
static int par209(_Complex int M(DC) p) { return sizeof p; }
static int par210(_Complex int M(TC) p) { return sizeof p; }
static int par211(_Complex int M(__SC__) p) { return sizeof p; }
static int par212(_Complex int M(CQI) p) { return sizeof p; }
static int par213(_Complex int M(CHI) p) { return sizeof p; }
static int par214(_Complex int M(CSI) p) { return sizeof p; }
static int par215(_Complex int M(CDI) p) { return sizeof p; }
static int par216(_Complex int M(CTI) p) { return sizeof p; }
static int par217(_Complex int M(__CQI__) p) { return sizeof p; }
static int par218(_Complex unsigned M(SC) p) { return sizeof p; }
static int par219(_Complex unsigned M(DC) p) { return sizeof p; }
static int par220(_Complex unsigned M(TC) p) { return sizeof p; }
static int par221(_Complex unsigned M(__SC__) p) { return sizeof p; }
static int par222(_Complex unsigned M(CQI) p) { return sizeof p; }
static int par223(_Complex unsigned M(CHI) p) { return sizeof p; }
static int par224(_Complex unsigned M(CSI) p) { return sizeof p; }
static int par225(_Complex unsigned M(CDI) p) { return sizeof p; }
static int par226(_Complex unsigned M(CTI) p) { return sizeof p; }
static int par227(_Complex unsigned M(__CQI__) p) { return sizeof p; }

/* Where the attribute is written: among the specifiers it is for every
   declarator, after a declarator for that one. */
int __attribute__((mode(DI))) s1, s2;
int d1 __attribute__((mode(DI))), d2;
int d3, d4 __attribute__((mode(QI))), d5;
__attribute__((mode(HI))) int p1, p2;
int l1 __attribute__((mode(QI))) __attribute__((mode(DI)));  /* the last one */
int al1 __attribute__((mode(DI), aligned(16))), al2;
int al3 __attribute__((mode(QI))) __attribute__((aligned(8))), al4;
typedef int T1 __attribute__((mode(DI)));
typedef int __attribute__((mode(DI))) T2;
typedef __attribute__((mode(DI))) int T3;
__attribute__((mode(DI))) typedef int T4;
typedef unsigned u8 __attribute__((mode(QI)));
typedef int wordt __attribute__((mode(word)));
typedef int T5;
T5 t5 __attribute__((mode(HI)));
typedef int A8 __attribute__((aligned(8)));
A8 a8 __attribute__((mode(QI)));  /* the typedef's alignment stays */
extern int ext __attribute__((mode(DI)));
long ext = 1L << 40;
int *ptr __attribute__((mode(DI)));  /* the mode a pointer has */
int (*fptr)(void) __attribute__((mode(pointer)));
const int cdi __attribute__((mode(DI))) = 5;

/* Values keep the width of the mode. */
unsigned gq __attribute__((mode(QI))) = 255;
int gh __attribute__((mode(HI))) = -2;
int gd __attribute__((mode(DI))) = 1L << 40;
unsigned gt __attribute__((mode(TI))) = 1;
float gf __attribute__((mode(DF))) = 0.1;
double gs __attribute__((mode(SF))) = 0.1;
float gl __attribute__((mode(TF))) = 0.1L;
static char after_gq = 7;

struct members {
	char c;
	int q __attribute__((mode(QI)));
	unsigned __attribute__((mode(HI))) h, h2;
	int d __attribute__((mode(DI))), i;
	float f __attribute__((mode(DF)));
	int __attribute__((mode(QI))) bf : 3;  /* gcc wants the mode before the width */
	unsigned __attribute__((mode(HI))) bg : 10, bh : 3;
	unsigned __attribute__((mode(DI))) wide : 30, wide2 : 30;
	char e;
};

/* An enumerated type takes the integer modes, with its own sign. */
enum small { S0, S1, S2 };
enum neg { N0 = -1, N1 };
typedef enum { B0, B1, B2 } B;
struct enums {
	B __attribute__((mode(byte))) a;
	enum small b __attribute__((mode(__byte__)));
	enum neg __attribute__((mode(QI))) c;
	enum small __attribute__((mode(DI))) d;
	enum small e;
};

static long params(int a __attribute__((mode(DI))), unsigned __attribute__((mode(QI))) b, char __attribute__((mode(HI))) c,
	float d __attribute__((mode(DF))), int __attribute__((mode(HI))) e)
{
	printf("params: %d %d %d %d %d: %ld %d %d %.17g %d\n", (int)sizeof a, (int)sizeof b, (int)sizeof c, (int)sizeof d,
		(int)sizeof e, a, b, c, d, e);
	return a + b;
}

/* The same in a prototype without names, and in an old-style definition. */
static long proto(int __attribute__((mode(DI))), unsigned __attribute__((mode(QI))));
static long proto(long a, unsigned char b) { return a + b; }
static long oldstyle(a, b) int a __attribute__((mode(DI))); unsigned __attribute__((mode(QI))) b;
{
	return sizeof a * 1000 + sizeof b * 100 + a + b;
}

static u8 ret_q(int x) { return x; }
static T1 ret_d(int x) { return (long)x << 20; }

int main(void)
{
	ROW(0, int, QI);
	ROW(1, int, HI);
	ROW(2, int, SI);
	ROW(3, int, DI);
	ROW(4, int, TI);
	ROW(5, int, byte);
	ROW(6, int, word);
	ROW(7, int, pointer);
	ROW(8, int, unwind_word);
	ROW(9, int, libgcc_cmp_return);
	ROW(10, int, libgcc_shift_count);
	ROW(11, int, __QI__);
	ROW(12, int, __HI__);
	ROW(13, int, __SI__);
	ROW(14, int, __DI__);
	ROW(15, int, __TI__);
	ROW(16, int, __byte__);
	ROW(17, int, __word__);
	ROW(18, int, __pointer__);
	ROW(19, int, __unwind_word__);
	ROW(20, unsigned, QI);
	ROW(21, unsigned, HI);
	ROW(22, unsigned, SI);
	ROW(23, unsigned, DI);
	ROW(24, unsigned, TI);
	ROW(25, unsigned, byte);
	ROW(26, unsigned, word);
	ROW(27, unsigned, pointer);
	ROW(28, unsigned, unwind_word);
	ROW(29, unsigned, libgcc_cmp_return);
	ROW(30, unsigned, libgcc_shift_count);
	ROW(31, unsigned, __QI__);
	ROW(32, unsigned, __HI__);
	ROW(33, unsigned, __SI__);
	ROW(34, unsigned, __DI__);
	ROW(35, unsigned, __TI__);
	ROW(36, unsigned, __byte__);
	ROW(37, unsigned, __word__);
	ROW(38, unsigned, __pointer__);
	ROW(39, unsigned, __unwind_word__);
	ROW(40, char, QI);
	ROW(41, char, HI);
	ROW(42, char, SI);
	ROW(43, char, DI);
	ROW(44, char, TI);
	ROW(45, char, byte);
	ROW(46, char, word);
	ROW(47, char, pointer);
	ROW(48, char, unwind_word);
	ROW(49, char, libgcc_cmp_return);
	ROW(50, char, libgcc_shift_count);
	ROW(51, char, __QI__);
	ROW(52, char, __HI__);
	ROW(53, char, __SI__);
	ROW(54, char, __DI__);
	ROW(55, char, __TI__);
	ROW(56, char, __byte__);
	ROW(57, char, __word__);
	ROW(58, char, __pointer__);
	ROW(59, char, __unwind_word__);
	ROW(60, signed char, QI);
	ROW(61, signed char, HI);
	ROW(62, signed char, SI);
	ROW(63, signed char, DI);
	ROW(64, signed char, TI);
	ROW(65, signed char, byte);
	ROW(66, signed char, word);
	ROW(67, signed char, pointer);
	ROW(68, signed char, unwind_word);
	ROW(69, signed char, libgcc_cmp_return);
	ROW(70, signed char, libgcc_shift_count);
	ROW(71, signed char, __QI__);
	ROW(72, signed char, __HI__);
	ROW(73, signed char, __SI__);
	ROW(74, signed char, __DI__);
	ROW(75, signed char, __TI__);
	ROW(76, signed char, __byte__);
	ROW(77, signed char, __word__);
	ROW(78, signed char, __pointer__);
	ROW(79, signed char, __unwind_word__);
	ROW(80, long, QI);
	ROW(81, long, HI);
	ROW(82, long, SI);
	ROW(83, long, DI);
	ROW(84, long, TI);
	ROW(85, long, byte);
	ROW(86, long, word);
	ROW(87, long, pointer);
	ROW(88, long, unwind_word);
	ROW(89, long, libgcc_cmp_return);
	ROW(90, long, libgcc_shift_count);
	ROW(91, long, __QI__);
	ROW(92, long, __HI__);
	ROW(93, long, __SI__);
	ROW(94, long, __DI__);
	ROW(95, long, __TI__);
	ROW(96, long, __byte__);
	ROW(97, long, __word__);
	ROW(98, long, __pointer__);
	ROW(99, long, __unwind_word__);
	ROW(100, unsigned long long, QI);
	ROW(101, unsigned long long, HI);
	ROW(102, unsigned long long, SI);
	ROW(103, unsigned long long, DI);
	ROW(104, unsigned long long, TI);
	ROW(105, unsigned long long, byte);
	ROW(106, unsigned long long, word);
	ROW(107, unsigned long long, pointer);
	ROW(108, unsigned long long, unwind_word);
	ROW(109, unsigned long long, libgcc_cmp_return);
	ROW(110, unsigned long long, libgcc_shift_count);
	ROW(111, unsigned long long, __QI__);
	ROW(112, unsigned long long, __HI__);
	ROW(113, unsigned long long, __SI__);
	ROW(114, unsigned long long, __DI__);
	ROW(115, unsigned long long, __TI__);
	ROW(116, unsigned long long, __byte__);
	ROW(117, unsigned long long, __word__);
	ROW(118, unsigned long long, __pointer__);
	ROW(119, unsigned long long, __unwind_word__);
	ROW(120, const short, QI);
	ROW(121, const short, HI);
	ROW(122, const short, SI);
	ROW(123, const short, DI);
	ROW(124, const short, TI);
	ROW(125, const short, byte);
	ROW(126, const short, word);
	ROW(127, const short, pointer);
	ROW(128, const short, unwind_word);
	ROW(129, const short, libgcc_cmp_return);
	ROW(130, const short, libgcc_shift_count);
	ROW(131, const short, __QI__);
	ROW(132, const short, __HI__);
	ROW(133, const short, __SI__);
	ROW(134, const short, __DI__);
	ROW(135, const short, __TI__);
	ROW(136, const short, __byte__);
	ROW(137, const short, __word__);
	ROW(138, const short, __pointer__);
	ROW(139, const short, __unwind_word__);
	ROW(140, volatile unsigned, QI);
	ROW(141, volatile unsigned, HI);
	ROW(142, volatile unsigned, SI);
	ROW(143, volatile unsigned, DI);
	ROW(144, volatile unsigned, TI);
	ROW(145, volatile unsigned, byte);
	ROW(146, volatile unsigned, word);
	ROW(147, volatile unsigned, pointer);
	ROW(148, volatile unsigned, unwind_word);
	ROW(149, volatile unsigned, libgcc_cmp_return);
	ROW(150, volatile unsigned, libgcc_shift_count);
	ROW(151, volatile unsigned, __QI__);
	ROW(152, volatile unsigned, __HI__);
	ROW(153, volatile unsigned, __SI__);
	ROW(154, volatile unsigned, __DI__);
	ROW(155, volatile unsigned, __TI__);
	ROW(156, volatile unsigned, __byte__);
	ROW(157, volatile unsigned, __word__);
	ROW(158, volatile unsigned, __pointer__);
	ROW(159, volatile unsigned, __unwind_word__);
	ROW(160, float, SF);
	ROW(161, float, DF);
	ROW(162, float, TF);
	ROW(163, float, __SF__);
	ROW(164, float, __DF__);
	ROW(165, float, __TF__);
	ROW(166, double, SF);
	ROW(167, double, DF);
	ROW(168, double, TF);
	ROW(169, double, __SF__);
	ROW(170, double, __DF__);
	ROW(171, double, __TF__);
	ROW(172, long double, SF);
	ROW(173, long double, DF);
	ROW(174, long double, TF);
	ROW(175, long double, __SF__);
	ROW(176, long double, __DF__);
	ROW(177, long double, __TF__);
	CROW(178, _Complex float, SC);
	CROW(179, _Complex float, DC);
	CROW(180, _Complex float, TC);
	CROW(181, _Complex float, __SC__);
	CROW(182, _Complex float, CQI);
	CROW(183, _Complex float, CHI);
	CROW(184, _Complex float, CSI);
	CROW(185, _Complex float, CDI);
	CROW(186, _Complex float, CTI);
	CROW(187, _Complex float, __CQI__);
	CROW(188, _Complex double, SC);
	CROW(189, _Complex double, DC);
	CROW(190, _Complex double, TC);
	CROW(191, _Complex double, __SC__);
	CROW(192, _Complex double, CQI);
	CROW(193, _Complex double, CHI);
	CROW(194, _Complex double, CSI);
	CROW(195, _Complex double, CDI);
	CROW(196, _Complex double, CTI);
	CROW(197, _Complex double, __CQI__);
	CROW(198, _Complex long double, SC);
	CROW(199, _Complex long double, DC);
	CROW(200, _Complex long double, TC);
	CROW(201, _Complex long double, __SC__);
	CROW(202, _Complex long double, CQI);
	CROW(203, _Complex long double, CHI);
	CROW(204, _Complex long double, CSI);
	CROW(205, _Complex long double, CDI);
	CROW(206, _Complex long double, CTI);
	CROW(207, _Complex long double, __CQI__);
	CROW(208, _Complex int, SC);
	CROW(209, _Complex int, DC);
	CROW(210, _Complex int, TC);
	CROW(211, _Complex int, __SC__);
	CROW(212, _Complex int, CQI);
	CROW(213, _Complex int, CHI);
	CROW(214, _Complex int, CSI);
	CROW(215, _Complex int, CDI);
	CROW(216, _Complex int, CTI);
	CROW(217, _Complex int, __CQI__);
	CROW(218, _Complex unsigned, SC);
	CROW(219, _Complex unsigned, DC);
	CROW(220, _Complex unsigned, TC);
	CROW(221, _Complex unsigned, __SC__);
	CROW(222, _Complex unsigned, CQI);
	CROW(223, _Complex unsigned, CHI);
	CROW(224, _Complex unsigned, CSI);
	CROW(225, _Complex unsigned, CDI);
	CROW(226, _Complex unsigned, CTI);
	CROW(227, _Complex unsigned, __CQI__);

	printf("specifiers: %d %d; declarator: %d %d; second: %d %d %d; prefix: %d %d; last: %d\n", (int)sizeof s1, (int)sizeof s2,
		(int)sizeof d1, (int)sizeof d2, (int)sizeof d3, (int)sizeof d4, (int)sizeof d5, (int)sizeof p1, (int)sizeof p2,
		(int)sizeof l1);
	printf("aligned: %d/%d %d/%d %d/%d %d/%d %d/%d\n", (int)sizeof al1, (int)_Alignof(al1), (int)sizeof al2,
		(int)_Alignof(al2), (int)sizeof al3, (int)_Alignof(al3), (int)sizeof al4, (int)_Alignof(al4),
		(int)sizeof a8, (int)_Alignof(a8));
	printf("typedefs: %d %d %d %d %d %d %d\n", (int)sizeof(T1), (int)sizeof(T2), (int)sizeof(T3), (int)sizeof(T4),
		(int)sizeof(u8), (int)sizeof(wordt), (int)sizeof t5);
	printf("u8 %s, word %s, T1 %s, t5 %s, ext %s %ld, ptr %d %d, fptr %d, cdi %s\n", NAME((u8)0), NAME((wordt)0), NAME((T1)0),
		NAME(t5), NAME(ext), ext, (int)sizeof ptr, (int)sizeof *ptr, (int)sizeof fptr,
		_Generic(&cdi, const long *: "const long", default: "other"));

	printf("globals: %d %d %ld %d %.17g %.9g %d %d\n", gq, gh, gd, (int)(gt << 100 >> 100), gf, (double)gs,
		gl == 0.1L, after_gq);
	gq++;
	gh *= 20000;
	gd *= 3;
	gt = ~gt;
	printf("stored: %d %d %ld %d %d\n", gq, gh, gd, (int)(gt >> 120), after_gq);

	struct members m = { 1, 300, 70000, 2, 1L << 33, 5, 0.1, -1, 1023, 7, 1 << 29, 3, 9 };
	printf("members: size %d align %d; q %d h %d h2 %d d %d i %d f %d e %d\n", (int)sizeof m, (int)_Alignof(struct members),
		OFF(struct members, q), OFF(struct members, h), OFF(struct members, h2), OFF(struct members, d),
		OFF(struct members, i), OFF(struct members, f), OFF(struct members, e));
	printf("members: %d %d %d %d %ld %d %.17g %d %d %d %d %d %d\n", m.c, m.q, m.h, m.h2, m.d, m.i, m.f, m.bf, m.bg, m.bh,
		(int)m.wide, (int)m.wide2, m.e);
	printf("bit-fields: %s %s %s\n", NAME(+m.bf), NAME(+m.bg), NAME(m.wide + 0));

	struct enums en = { B2, S1, N0, S2, S2 };
	printf("enums: size %d; %d %d %d %d %d; %d %d %d %d %d; signed %d %d %d\n", (int)sizeof en, (int)sizeof en.a,
		(int)sizeof en.b, (int)sizeof en.c, (int)sizeof en.d, (int)sizeof en.e, en.a, en.b, en.c, (int)en.d, en.e,
		(__typeof__(en.a))-1 < 0, (__typeof__(en.c))-1 < 0, (__typeof__(en.d))-1 < 0);
	en.a = 257;
	en.c = 255;
	printf("enums stored: %d %d\n", en.a, en.c);

	printf("params: %ld\n", params(1L << 40, 0x1ff, 0x1ffff, 0.1, 0x12345));
	printf("proto %ld, old-style %ld, returns %d %ld\n", proto(1L << 40, 0x101), oldstyle(5, 0x102),
		ret_q(0x1ff), ret_d(1 << 30));

	/* Type names, in a block, in a for statement, with typeof. */
	printf("type names: %d %d %d %d %d\n", (int)sizeof(int __attribute__((mode(DI)))),
		(int)_Alignof(int __attribute__((mode(TI)))), (int)(unsigned __attribute__((mode(QI))))0x1ff,
		(int)(int __attribute__((mode(QI))))0x1ff, (int)(char __attribute__((mode(HI))))0x1ffff);
	typedef unsigned unsigned32 __attribute__((mode(SI)));
	unsigned32 u32 = -1;
	int loc __attribute__((mode(QI))) = 300;
	static unsigned sloc __attribute__((mode(HI))) = 70000;
	register int reg __attribute__((mode(DI))) = 1L << 40;
	__typeof__(loc) __attribute__((mode(DI))) ty = 1L << 41;
	__typeof__(u32 + 1L) ty2 __attribute__((mode(HI))) = 70000;
	printf("locals: %u %d %d %ld %ld %d; %d %d\n", u32, loc, sloc, reg, ty, ty2, (int)sizeof ty, (int)sizeof ty2);
	for (int i __attribute__((mode(DI))) = 1L << 40; i; i = 0)
		printf("for: %d %ld\n", (int)sizeof i, i);
	return 0;
}
