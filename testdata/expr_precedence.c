/* Operator precedence and associativity (C11 6.5). Each line prints the bare
   expression, the grouping C requires, and the grouping a wrong parse would
   give; the first two must agree and the third must differ. */
int printf(const char *fmt, ...);

int seven_or(long *x);
struct node { long v; struct node *next; long arr[2]; };

static void show(const char *name, long bare, long right, long wrong)
{
	printf("%s %ld %ld %ld%s\n", name, bare, right, wrong, bare == right && right != wrong ? "" : " BAD");
}

int main(void)
{
	long zero = 0, one = 1, two = 2, three = 3, four = 4, five = 5, six = 6, eight = 8;
	long a, b, c;
	long arr[3];
	long *p;
	struct node n1, n2;

	/* adjacent binary levels, both operand orders */
	show("|| &&", one || zero && zero, one || (zero && zero), (one || zero) && zero);
	show("&& ||", zero && zero || one, (zero && zero) || one, zero && (zero || one));
	show("&& |", zero && one | one, zero && (one | one), (zero && one) | one);
	show("| &&", two | one && zero, (two | one) && zero, two | (one && zero));
	show("| ^", one | one ^ one, one | (one ^ one), (one | one) ^ one);
	show("^ |", one ^ one | one, (one ^ one) | one, one ^ (one | one));
	show("^ &", one ^ three & two, one ^ (three & two), (one ^ three) & two);
	show("& ^", two & three ^ one, (two & three) ^ one, two & (three ^ one));
	show("& ==", six & two == two, six & (two == two), (six & two) == two);
	show("!= &", two != zero & two, (two != zero) & two, two != (zero & two));
	show("== <", two == two < three, two == (two < three), (two == two) < three);
	show("> !=", three > two != one, (three > two) != one, three > (two != one));
	show("< <<", one < one << two, one < (one << two), (one < one) << two);
	show(">> >=", eight >> two >= one, (eight >> two) >= one, eight >> (two >= one));
	show("<< +", one << two + one, one << (two + one), (one << two) + one);
	show("- >>", eight - four >> one, (eight - four) >> one, eight - (four >> one));
	show("+ *", two + three * four, two + (three * four), (two + three) * four);
	show("/ -", eight / four - two, (eight / four) - two, eight / (four - two));
	show("% +", five % three + one, (five % three) + one, five % (three + one));

	/* left associativity */
	show("- -", eight - three - two, (eight - three) - two, eight - (three - two));
	show("/ *", eight / two * four, (eight / two) * four, eight / (two * four));
	show("% *", eight % five * two, (eight % five) * two, eight % (five * two));
	show("<< <<", one << two << three, (one << two) << three, one << (two << three));
	show(">> <<", eight >> two << one, (eight >> two) << one, eight >> (two << one));
	show("< <", three < two < one, (three < two) < one, three < (two < one));
	show("== ==", two == two == one, (two == two) == one, two == (two == one));

	/* unary, cast, postfix */
	show("- *", -two + three, (-two) + three, -(two + three));
	show("! ==", !one == two, (!one) == two, !(one == two));
	show("~ &", ~one & two, (~one) & two, ~(one & two));
	show("cast +", (unsigned char)255 + one, ((unsigned char)255) + one, (unsigned char)(255 + one));
	show("sizeof +", sizeof(char) + four, sizeof(char) + four, sizeof((char)four));
	arr[0] = 10; arr[1] = 20; arr[2] = 30;
	p = arr;
	a = *p++;
	show("*p++", a, 10, 11);
	show("p moved", *p, 20, 10);
	a = ++*p;
	show("++*p", a, 21, 30);
	show("-x[]", -arr[2], -(arr[2]), 30);
	n1.v = 7; n1.next = &n2; n2.v = 9; n2.next = &n1; n1.arr[1] = 5;
	show("*&->", (&n1)->next->v, 9, 7);
	show("-x->y", -n1.next->v + one, (-(n1.next->v)) + one, -(n1.next->v + one));
	show("!x.y", !n1.v || zero, (!(n1.v)) || zero, 1);
	show("&x.a[]", *&n1.arr[1], 5, 7);

	/* conditional: below ||, right associative, middle operand unrestricted */
	show("|| ?:", zero || one ? two : three, (zero || one) ? two : three, zero || (one ? two : three));
	show("?: +", one ? two : three + four, one ? two : (three + four), (one ? two : three) + four);
	show("?: ?:", one ? two : zero ? three : four, one ? two : (zero ? three : four), (one ? two : zero) ? three : four);
	show("?,:", one ? a = five, six : three, 6, 5);

	/* assignment: right associative, lowest but for comma */
	a = b = c = four;
	show("= =", a + b + c, 12, 4);
	a = zero ? one : two | four;
	show("= ?:", a, 6, 2);
	a = eight; b = two;
	a -= b *= three;
	show("-= *=", a, 2, 18);
	a = five; a <<= one + one;
	show("<<= +", a, 20, 11);
	a = seven_or(&b) ? b = three : four;
	show("?= :", a + b, 6, 4);

	/* comma */
	b = (a = two, a + one);
	show(", =", b, 3, 2);
	a = one, two;
	show("= ,", a, 1, 2);
	return 0;
}

int seven_or(long *x) { *x = 7; return 1; }
