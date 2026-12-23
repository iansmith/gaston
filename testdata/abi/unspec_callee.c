/* The high bits of a register or stack slot that holds a narrow argument are
   undefined: the callee has to extend the value itself. */
typedef unsigned short u16; /* gaston does not parse a named "unsigned short" parameter yet */
void putl(long v);

long narrow(signed char a, unsigned char b, short c, u16 d,
            int e, unsigned int f, long g, long h,
            signed char i, unsigned char j, short k, u16 l,
            int m, unsigned int n)
{
	putl(a); putl(b); putl(c); putl(d); putl(e); putl(f); putl(g); putl(h);
	putl(i); putl(j); putl(k); putl(l); putl(m); putl(n);
	return e;
}
