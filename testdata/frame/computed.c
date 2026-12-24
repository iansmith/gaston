/* A computed goto may go to every label: what is needed at any of them is
   needed at every indirect jump. An interpreter with a table of labels, in the
   shape of a threaded-code loop, with temporaries and struct values in each
   case, and expressions that wait across an indirect jump. */
#include <stdio.h>

struct val { long tag; long num; double f; };

static struct val mk(long tag, long num) { struct val v = { tag, num, num * 0.5 }; return v; }
static struct val add(struct val a, struct val b) { return mk(a.tag ^ b.tag, a.num + b.num); }
static long weight(struct val v) { return v.tag * 3 + v.num + (long)v.f; }

enum { PUSH, ADD, MUL, DUP, SWAP, JNZ, DEC, MIX, SEL, HALT, NOPS };

static long run(const unsigned char *code, long seed)
{
	static const void *const table[NOPS] = {
		[PUSH] = &&op_push, [ADD] = &&op_add, [MUL] = &&op_mul, [DUP] = &&op_dup, [SWAP] = &&op_swap,
		[JNZ] = &&op_jnz, [DEC] = &&op_dec, [MIX] = &&op_mix, [SEL] = &&op_sel, [HALT] = &&op_halt,
	};
	struct val stack[32];
	struct val *sp = stack;
	const unsigned char *pc = code;
	long steps = 0;

#define NEXT do { steps++; goto *table[*pc++]; } while (0)
	NEXT;
op_push:
	*sp++ = mk(*pc, seed + *pc * 7);
	pc++;
	NEXT;
op_add:
	sp--;
	sp[-1] = add(sp[-1], sp[0]);
	NEXT;
op_mul:
	sp--;
	sp[-1] = mk(sp[-1].tag + sp[0].tag, (sp[-1].num * sp[0].num) % 1000003 + weight(add(sp[-1], mk(1, steps))));
	NEXT;
op_dup:
	sp[0] = sp[-1];
	sp++;
	NEXT;
op_swap: {
		struct val t = sp[-1];
		sp[-1] = sp[-2];
		sp[-2] = t;
	}
	NEXT;
op_jnz:
	if (sp[-1].num % 7 != 0 && steps < 400)
		pc = code + *pc;
	else
		pc++;
	NEXT;
op_dec:
	sp[-1].num -= 1 + (weight(sp[-1]) & 1);
	NEXT;
op_mix:
	/* The first operand waits while a jump through a table of its own runs. */
	sp[-1].num = (sp[-1].num * 3 + steps) + ({
		static const void *const inner[3] = { &&in_a, &&in_b, &&in_c };
		long v = sp[-1].tag;
		goto *inner[(sp[-1].num & 0x7fffffff) % 3];
	in_a:	v += weight(mk(2, steps)); goto in_done;
	in_b:	v ^= weight(add(sp[-1], sp[-1])); goto in_done;
	in_c:	v -= steps * 5;
	in_done: v;
	}) - (sp[-1].tag << 2);
	NEXT;
op_sel:
	sp[-1] = (sp[-1].num & 1) ? add(sp[-1], mk(3, 11)) : mk(sp[-1].tag + 1, weight(sp[-1]));
	NEXT;
op_halt:
	return weight(sp[-1]) * 31 + steps + (sp - stack);
}

int main(void)
{
	static const unsigned char prog1[] = { PUSH, 5, PUSH, 9, ADD, DUP, MUL, MIX, SEL, HALT };
	static const unsigned char prog2[] = {
		PUSH, 40, PUSH, 3,          /* 0 */
		SWAP, DEC, MIX, SWAP,       /* 4: loop */
		DUP, MUL, SEL, SWAP,        /* 8 */
		JNZ, 4,                     /* 12 */
		ADD, MIX, HALT,
	};
	for (long seed = 0; seed < 5; seed++)
		printf("%ld %ld\n", run(prog1, seed * 12345 + 1), run(prog2, seed * 777 - 3));
	return 0;
}
