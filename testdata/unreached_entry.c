/* A statement whose start nothing reaches is compiled from the first label in
 * it on, as under gcc -O0, which builds the flow graph first: the arm of an if
 * that the condition excludes, the body of a loop whose condition is false,
 * and what such a statement contains. undef() and undef_pair() have no
 * definition, and both compilers link this file. Every function is entered at
 * each of its labels in turn: unreached_entry.want is the output of gcc's
 * program. */
#include <stdio.h>

struct pair { int a, b; };

int undef(int);
struct pair undef_pair(void);

static void p(int v) { printf(" %d", v); }
static int count(int v) { printf(" c"); return v; }
static void cl(int *v) { p(100 + *v); }

/* The arm that the condition excludes. */
static void arms(int x)
{
	if (x == 1) goto a;
	if (x == 2) goto b;
	if (x == 3) goto c;
	if (x == 4) goto d;
	if (x == 5) goto e;
	if (x == 6) goto f;
	if (0) { undef(1); a: p(1); }
	if (1) { p(2); } else { undef(2); b: p(3); }
	if (count(x) && 0) { undef(3); c: p(4); }
	if (0) { undef(4); } else if (0) { undef(5); d: p(5); } else { p(6); }
	if (0) e: p(7); else p(8);
	if (0) { undef(6); f: p(9); } else p(10);
	p(11);
}

/* A case label is such a label (gcc.c-torture/execute/medce-1.c). */
static void cases(int x)
{
	switch (x) {
	case 0:
		if (0) { undef(10); case 1: p(1); }
		p(2);
		if (1) { p(3); } else { undef(11); case 2: p(4); }
		while (0) { undef(12); case 3: p(5); }
		for (p(6); 0; p(7)) { undef(13); case 4: p(8); }
		break;
		undef(14);
		{ undef(15); case 5: p(9); }
		break;
	default:
		p(10);
	}
}

/* What the statement contains is not reached at its start either: a block,
 * the condition of an if and both its arms. */
static void nested(int x)
{
	if (x == 1) goto a;
	if (x == 2) goto b;
	if (x == 3) goto c;
	if (x == 4) goto d;
	if (x == 5) goto e;
	if (x == 6) goto f;
	if (x == 7) goto g;
	if (0) { undef(20); { undef(21); a: p(1); } p(2); }
	if (0) { if (undef(22)) { undef(23); b: p(3); } else { undef(24); } p(4); }
	if (0) { if (0) { undef(25); c: p(5); } p(6); }
	if (0) { undef(26); if (undef(27)) d: p(7); else undef(28); }
	if (0) { if (undef(29)) { undef(30); e: p(8); } else { undef(31); f: p(9); } p(10); }
	p(11);
	return;
	undef(32);
	{ undef(33); g: p(12); }
	p(13);
}

/* A loop there: the condition is reached if the body leads to it, and then
 * the start of the body; what initializes a for statement is not. */
static void loops(int x)
{
	int n = 0;
	if (x == 1) goto a;
	if (x == 2) goto b;
	if (x == 3) goto c;
	if (x == 4) goto d;
	if (x == 5) goto e;
	if (x == 6) goto f;
	if (x == 7) goto g;
	if (x == 8) goto h;
	if (x == 9) goto i;
	if (x == 10) goto j;
	if (x == 11) goto k;
	if (x == 12) goto l;
	if (0) { undef(40); while (n++ < 2) { p(1); a: p(2); } p(3); }
	if (0) { for (undef(41); n++ < 5; p(4)) { p(5); b: p(6); } p(7); }
	if (0) { do { p(8); c: p(9); } while (n++ < 8); p(10); }
	if (0) { do { undef(42); d: p(11); } while (0); p(12); }
	if (0) { do { undef(43); e: p(13); continue; undef(44); } while (0); p(14); }
	if (0) { while (undef(45)) { undef(46); f: p(15); goto past; } undef(47); }
past:
	if (0) { for (; undef(48); undef(49)) { undef(50); g: p(16); break; } p(17); }
	if (0) { undef(51); switch (undef(52)) { case 1: undef(53); h: p(18); case 2: p(19); break; default: undef(54); } p(20); }
	while (0) { undef(55); i: p(21); }
	while (count(1) && 0) { undef(56); j: p(22); }
	for (p(23); 0; p(24)) { undef(57); k: p(25); }
	for (;;) { p(26); break; undef(58); l: p(27); }
	p(28);
}

/* An object declared there exists, and is not initialized. */
static void decls(int x)
{
	if (x == 1) goto a;
	if (x == 2) goto b;
	if (x == 3) goto c;
	if (x == 4) goto d;
	if (x == 6) goto e;
	if (0) { int v = undef(60); a: v = 1; p(v); }
	if (0) {
		int arr[3] = { undef(61), 1, 2 };
		struct pair s = { undef(62), 2 }, t = undef_pair();
	b:
		arr[0] = 2;
		s.a = 3;
		t.b = 4;
		p(arr[0] + s.a + t.b);
	}
	if (0) { int v __attribute__((cleanup(cl))) = undef(63); c: v = 4; p(v); }
	if (0) { for (int i = undef(64), j = 0; j < 2; j++) { p(5); d: i = 6; j = 1; p(i); } }
	switch (x) { int v = undef(65); case 5: v = 7; p(v); }
	p(8);
	return;
	int n = sizeof(struct late { int m; }) + undef(66);
e:
	{ struct late v; v.m = 9; n = 1; p(v.m + n); }
}

/* In a switch whose dispatch is known, or is not reached. */
static void known(int x)
{
	if (x == 1) goto a;
	if (x == 4) goto b;
	switch (2) { case 1: undef(70); { undef(71); a: p(1); } p(2); case 2: p(3); }
	switch (x) { case 2: p(4); return; undef(72); { undef(73); case 3: p(5); } p(6); }
	p(7);
	return;
	switch (undef(74)) { case 1: undef(75); if (undef(76)) { undef(77); b: p(8); } p(9); break; case 2: undef(78); }
	p(10);
}

/* A label whose address is taken. */
static void computed(int x)
{
	void *to = x ? &&a : &&b;
	goto *to;
	if (0) { undef(80); a: p(1); }
b:
	p(2);
}

static void run(const char *name, void (*f)(int), int n)
{
	for (int x = 0; x <= n; x++) {
		printf("%s %d:", name, x);
		f(x);
		printf("\n");
	}
}

int main(void)
{
	run("arms", arms, 6);
	run("cases", cases, 6);
	run("nested", nested, 7);
	run("loops", loops, 12);
	run("decls", decls, 6);
	run("known", known, 4);
	run("computed", computed, 1);
	return 0;
}
