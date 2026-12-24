/* C90 has no "//" comment: with -std=c89 gcc reads two division signs where
   a program of C90 may have them, which is before a comment that begins with
   the second one, in a directive, and in lines that #if skips. */
int printf(const char *, ...);

#define N 1 // one
#define S(x) #x
#define XS(x) S(x)
#define HALF(x) ((x) //* the half of it */ 2)

int main(void)
{
	int a = 8 //* eight over */ 2
		;
	int b = 100 / /* a comment */ 5 //**/ 2
		;
	printf("%d %d %d\n", a, b, HALF(14));
	printf("%s\n", XS(N));
#if 0
	// nothing of this is read / it need not be C
#endif
	return 0;
}
