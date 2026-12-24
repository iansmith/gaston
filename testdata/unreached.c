/* Statements that nothing reaches are not compiled, as under gcc -O0, which
 * builds the flow graph first: undef() has no definition, and both compilers
 * link this file. What is reached runs as written: unreached.want is the
 * output of gcc's program. */
#include <stdio.h>

int undef(int);

static int calls;
static int count(int v) { calls++; return v; }

/* A switch whose controlling expression has one value in every execution. */
static int known_switch(int x)
{
	int r = 0;
	switch (x && 0) { case 1: r = undef(1); }
	switch (x && 0) { case 0: r += 1; break; case 1: r = undef(2); break; default: r = undef(3); }
	switch (0) { case 1: r = undef(4); }
	switch (2) { case 0: r = undef(5); break; case 2: r += 2; break; default: r = undef(6); }
	switch (x || 1) { case 0: r = undef(7); break; case 1: r += 4; }
	switch (x * 0) { case 5: r = undef(8); }
	switch (1) { case 0: r = undef(9); case 1: r += 8; case 2: r += 16; break; case 3: r = undef(10); }
	switch (x && 0) { default: r += 32; break; case 1: r = undef(11); }
	switch (x && 0) { case 1: { r = undef(12); } case 0: r += 64; }
	switch ((long)(x && 0)) { case 1: r = undef(13); }
	switch (sizeof(int) == 4) { case 0: r = undef(14); }
	switch (x > 100 || !0) { case 0: r = undef(15); break; default: r = undef(16); break; case 1: r += 128; }
	switch ((x, 3)) { case 3: r += 256; break; case 4: r = undef(17); }
	switch (-1L) { case 0xffffffff: r = undef(18); break; case -1: r += 512; }
	switch ((unsigned char)300) { case 300: r = undef(19); break; case 44: r += 1024; }
	switch (0) { }
	switch (7) { r = undef(20); }
	switch (7) { r = undef(21); default: r += 2048; }
	return r; /* 4095 */
}

/* The controlling expression is evaluated, once, for what it does. */
static int evaluated(int x)
{
	int r = 0;
	calls = 0;
	switch (count(x) && 0) { case 1: r = undef(22); break; case 0: r += 1; }
	switch (count(x) || 1) { case 0: r = undef(23); break; default: r += 2; }
	switch (count(x) * 0) { case 0: r += 4; break; case 1: r = undef(24); }
	switch ((count(x), 0)) { case 5: r = undef(25); }
	switch (0 && count(x)) { case 1: r = undef(26); }
	do { r += 8; } while (count(x) && 0);
	return r * 100 + calls; /* 1505 */
}

/* The selected label is reached, and what follows it is reached from there. */
static int falls(int x)
{
	int r = 0;
	switch (x && 0) { case 0: r += 1; case 1: r += 2; case 2: r += 4; break; case 3: r = undef(27); }
	switch (1) { case 0: r = undef(28); break; case 1: case 2: r += 8; if (x) break; r += 16; case 3: r += 32; }
	switch (0) { case 0: if (x > 50) { case 1: r += 64; } r += 128; }
	switch (0) while (x-- > 0) { case 1: r += 256; case 0: r += 512; }
	switch (2) {
		int v;
	case 1:
		r = undef(29);
		break;
	case 2:
		v = 1024;
		r += v;
		for (int i = 0; i < 3; i++) {
			if (i == 1) continue;
			if (i == 2) break;
			r += 2048;
		}
		break;
		r = undef(30);
	case 3:
		r = undef(31);
	}
	return r; /* 1 2 4 8 (x=3: break) 128 then the loop: x=3 → 512, 256+512, 256+512, 256+512 = 2816; 1024, 2048 */
}

/* A label in what a known switch does not select is still a way in. */
static int labels(int x)
{
	int r = 0;
	switch (x && 0) {
	case 1:
		r = undef(32);
	again:
		r += 1;
		break;
	case 0:
		r += 2;
		if (r < 10) goto again;
	}
	switch (0) { case 0: goto out; r = undef(33); case 1: r = undef(34); }
out:
	if (x) goto past;
	r += 100;
	goto past;
	r = undef(35);
past:
	return r; /* 3 */
}

/* A switch whose value is not known: nothing reaches what precedes the first
 * label, and every label is reached. */
static int unknown_switch(int x)
{
	int r = 0;
	switch (x) {
		r = undef(37);
		int v;
	case 1:
		v = 5;
		r += v;
		break;
		r = undef(38);
	case 2:
		r += 10;
		return r;
		r = undef(39);
	default:
		r += 20;
	}
	return r;
}

/* Loops that do not end, and what follows a jump. */
static int loops(int x)
{
	int r = 0;
	if (x == 1) { while (x || 1) { if (++r > 3) return r; } r = undef(40); }
	if (x == 2) { for (;;) { if (++r > 4) return r; } r = undef(41); }
	if (x == 3) { do { if (++r > 5) return r; } while (x || 1); r = undef(42); }
	if (x == 4) { while (1) { if (++r > 6) goto done; } r = undef(43); }
	if (x == 5) { for (; x || 1; r++) { if (r > 7) break; } r += 100; }
	if (x == 6) { do { r += 9; break; r = undef(44); } while (1); r += 100; }
	if (x == 7) { do { r += 10; return r; } while (0); r = undef(45); }
	if (x == 8) { for (;;) { r++; if (r < 3) continue; return r + 8; r = undef(46); } }
	if (x == 9) { while (x) { r = 12; break; r = undef(47); } return r; r = undef(48); }
	if (x == 10) { if (r) return 1; else return 13; r = undef(49); }
	if (x == 11) { { return 14; } r = undef(50); }
	if (x == 12) { do { if (r++ < 3) continue; return r + 11; } while (1); r = undef(51); }
	if (x == 13) { r = 16; __builtin_abort(); r = undef(52); }
	return r;
done:
	return r;
	r = undef(36);
}

/* What follows a loop that ends, or a statement that can be left, is reached. */
static int reached(int x)
{
	int r = 0;
	do { r += 1; } while (x && 0);
	r += 2;
	for (; x || 1;) { if (r) break; }
	r += 4;
	if (x) while (x || 1) { r += 8; break; } else r = -100;
	r += 16;
	do { if (x) continue; return -1; } while (0);
	r += 32;
	while (x || 1) { switch (x) { case 3: break; } break; }
	r += 64;
	do { switch (x) { default: continue; } } while (0);
	r += 128;
	if (x) { goto in; }
	for (;;) { in: r += 256; break; }
	{ if (x) goto skip; return -2; skip: r += 512; }
	switch (x) { case 3: return r + 1024; }
	return -3;
}

int main(void)
{
	printf("known switch: %d\n", known_switch(3));
	printf("evaluated: %d\n", evaluated(3));
	printf("falls: %d\n", falls(3));
	printf("labels: %d %d\n", labels(3), labels(1));
	printf("unknown switch: %d %d %d\n", unknown_switch(1), unknown_switch(2), unknown_switch(3));
	printf("loops:");
	for (int i = 1; i <= 12; i++)
		printf(" %d", loops(i));
	printf("\nreached: %d\n", reached(3));
	return 0;
}
