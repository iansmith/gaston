/* A range designator with the address of a label as its value, in a static
   and in an automatic table: an interpreter that dispatches by computed goto
   fills the unused opcodes of its table this way. */
int printf(const char *, ...);
enum { OP_a, OP_b, OP_c, OP_COUNT };
static int run(const unsigned char *pc) {
	static const void * const dispatch_table[256] = {
		[OP_a] = &&case_a, [OP_b] = &&case_b, [OP_c] = &&case_c,
		[ OP_COUNT ... 255 ] = &&case_default
	};
	void *autos[8] = { [0 ... 5] = &&case_default, [2 ... 3] = &&case_a, &&case_b };
	int acc = 0, n = 0;
	for (int i = 0; i < 8; i++) n += (autos[i] == &&case_default) + 10 * (autos[i] == &&case_a) + 100 * (autos[i] == &&case_b) + 1000 * (autos[i] == 0);
	for (int i = OP_COUNT; i < 256; i++) n += 10000 * (dispatch_table[i] != &&case_default);
	printf("%d\n", n);
	goto *dispatch_table[*pc++];
case_a: acc += 1; goto *dispatch_table[*pc++];
case_b: acc += 10; goto *dispatch_table[*pc++];
case_c: acc += 100; goto *dispatch_table[*pc++];
case_default: return acc;
}
int main(void) {
	static const unsigned char prog[] = { OP_a, OP_b, OP_b, OP_c, OP_a, 200 }, other[] = { OP_c, OP_c, 3 }, last[] = { 255 };
	printf("%d %d %d\n", run(prog), run(other), run(last));
	return 0;
}
