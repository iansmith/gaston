// Case ranges in a switch whose value is the same in every execution: the
// label is chosen when the program is compiled, and what it does not lead to
// is not compiled at all. The value must be found in a range as it is found
// when the program runs: in the order of the type of the switch.
#include <stdio.h>

static int calls;
static int side(int x) { calls++; return x; }

static const char *classify(void) {
	switch (sizeof(long) * 8) {
	case 1 ... 16: return "small";
	case 17 ... 32: return "word";
	case 33 ... 64: return "long";
	default: return "huge";
	}
}

int main(void) {
	switch (5) {
	case 1 ... 3: puts("5: 1 ... 3"); break;
	case 4 ... 9: puts("5: 4 ... 9"); break;
	default: puts("5: default");
	}
	switch (0) {
	case 1 ... 3: puts("0: 1 ... 3"); break;
	case 4 ... 9: puts("0: 4 ... 9"); break;
	default: puts("0: default");
	}
	switch (9) { // the last value of a range, and the first of the next
	case 1 ... 9: puts("9: 1 ... 9"); break;
	case 10 ... 20: puts("9: 10 ... 20"); break;
	}
	switch (10) {
	case 1 ... 9: puts("10: 1 ... 9"); break;
	case 10 ... 20: puts("10: 10 ... 20"); break;
	}
	switch (-5) {
	case -10 ... -1: puts("-5: -10 ... -1"); break;
	case 0 ... 10: puts("-5: 0 ... 10"); break;
	default: puts("-5: default");
	}
	switch (0xfffffff0u) { // unsigned: above 0x80000000, not below 0
	case 0 ... 5: puts("0xfffffff0u: 0 ... 5"); break;
	case 0x80000000u ... 0xffffffffu: puts("0xfffffff0u: upper half"); break;
	default: puts("0xfffffff0u: default");
	}
	switch (-1) { // int: -1 is below 0, and the unsigned bounds are converted
	case 0 ... 5: puts("-1: 0 ... 5"); break;
	case -3 ... -1: puts("-1: -3 ... -1"); break;
	default: puts("-1: default");
	}
	switch (0x100000005L) {
	case 0 ... 0xffffffffL: puts("0x100000005L: 32 bits"); break;
	case 0x100000000L ... 0x1ffffffffL: puts("0x100000005L: 33 bits"); break;
	default: puts("0x100000005L: default");
	}
	switch (-1UL) {
	case 0 ... 0x7fffffffffffffffUL: puts("-1UL: lower half"); break;
	case 0x8000000000000000UL ... 0xffffffffffffffffUL: puts("-1UL: upper half"); break;
	}
	switch (-1L) {
	case -0x7fffffffffffffffL - 1 ... -1: puts("-1L: negative"); break;
	case 0 ... 0x7fffffffffffffffL: puts("-1L: not negative"); break;
	}
	switch ((unsigned char)200) { // promoted to int
	case -128 ... -1: puts("200: negative"); break;
	case 128 ... 255: puts("200: 128 ... 255"); break;
	default: puts("200: default");
	}
	switch (2) { // falls through into the next label
	case 1 ... 3: puts("2: 1 ... 3");
	case 7: puts("2: 7"); break;
	default: puts("2: default");
	}
	switch (50) { // no label has it
	case 1 ... 3: puts("50: 1 ... 3"); break;
	case 60 ... 70: puts("50: 60 ... 70"); break;
	}
	switch (4) { // a range of one value, and the default before it
	default: puts("4: default"); break;
	case 4 ... 4: puts("4: 4 ... 4"); break;
	}
	switch ((side(1), 7)) { // known, and the operand is evaluated all the same
	case 5 ... 9: puts("7: 5 ... 9"); break;
	default: puts("7: default");
	}
	switch (3) { // the label is inside a statement of the block
	case 0:
		if (calls > 100) {
	case 1 ... 5:
			puts("3: 1 ... 5, inside if");
		}
		break;
	default: puts("3: default");
	}
	for (int i = 0; i < 2; i++) {
		switch (i ? 'x' : 'x') {
		case 'a' ... 'z': puts("x: a ... z"); continue;
		case 'A' ... 'Z': puts("x: A ... Z"); break;
		}
		puts("not reached");
	}
	printf("%s %d\n", classify(), calls);
	return 0;
}
