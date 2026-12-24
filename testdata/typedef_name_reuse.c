/* A label and an enumeration constant of a block may have the name of a
   typedef of an enclosing scope: labels have a name space of their own, and
   the constant hides the typedef from the end of its enumerator to the end
   of the block. */
int printf(const char *, ...);
typedef char T;
typedef long U;

static int labels(int n) {
	int steps = 0;
	T c = 3; /* the type */
T:
	steps++;
	if (n-- > 0)
		goto T;
	{
		T d = (T)(c + steps); /* still the type */
		return d * 10 + (int)sizeof(T);
	}
}

static int in_switch(int c) {
	switch (c) {
	case 1:
	T:
		return 10;
	case 2:
		if (c)
		U:
			c = 1;
		goto T;
	}
	return 0;
}

static int enumerators(void) {
	int before = sizeof(T);                    /* 1: the typedef */
	enum { T = sizeof(T) + 4, U = sizeof(T) }; /* 5, then the size of the constant T */
	return before * 100 + T * 10 + U;
}

static int inner(void) {
	int r;
	{
		enum e { A, T, B = T + 5 };
		r = T * 100 + B * 10;
	}
	T back = 7; /* the typedef again */
	return r + back + (int)sizeof back;
}

static int in_expr(void) {
	int s = sizeof(enum { U = 9 });
	return s * 10 + U;
}

static int after(void) {
	T x = 100;
	U y = 1;
	return x + (int)sizeof y;
}

int main(void) {
	printf("%d %d %d\n", labels(0), labels(2), in_switch(1) + in_switch(2));
	printf("%d %d %d %d\n", enumerators(), inner(), in_expr(), after());
	return 0;
}
