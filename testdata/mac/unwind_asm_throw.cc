// C++ around C of gaston (GAST-182). Values stay in registers that a
// function keeps for its caller. C changes those registers in an asm
// statement and calls thrower(), which throws. The handler finds the values.
extern "C" int printf(const char *, ...);
extern "C" void unwind_asm_clobber(void (*cb)(void));

static int fails;

extern "C" void thrower(void)
{
	throw 7;
}

static int caught(void)
{
	register long r19 asm("x19") = 0x1919191919191919L;
	register long r20 asm("x20") = 0x2020202020202020L;
	register long r21 asm("x21") = 0x2121212121212121L;
	register long r22 asm("x22") = 0x2222222222222222L;
	register long r23 asm("x23") = 0x2323232323232323L;
	register long r24 asm("x24") = 0x2424242424242424L;
	register long r25 asm("x25") = 0x2525252525252525L;
	register long r26 asm("x26") = 0x2626262626262626L;
	register long r27 asm("x27") = 0x2727272727272727L;
	register long r28 asm("x28") = 0x2828282828282828L;
	try {
		unwind_asm_clobber(thrower);
	} catch (int thrown) {
		if (thrown != 7)
			fails++;
	}
	if (r19 != 0x1919191919191919L)
		fails++;
	if (r20 != 0x2020202020202020L)
		fails++;
	if (r21 != 0x2121212121212121L)
		fails++;
	if (r22 != 0x2222222222222222L)
		fails++;
	if (r23 != 0x2323232323232323L)
		fails++;
	if (r24 != 0x2424242424242424L)
		fails++;
	if (r25 != 0x2525252525252525L)
		fails++;
	if (r26 != 0x2626262626262626L)
		fails++;
	if (r27 != 0x2727272727272727L)
		fails++;
	if (r28 != 0x2828282828282828L)
		fails++;
	return fails;
}

int main(void)
{
	int n = caught();
	printf("%d\n", n);
	return n != 0;
}
