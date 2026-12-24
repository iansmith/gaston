/* Escape sequences out of range lose the bits that the element does not have. */
#include <stddef.h>
#include <stdio.h>

int main(void)
{
	const char *s = "\x141\542" "\x1234567863";
	const wchar_t *w = "\x100" L"\x123456789";
	int one = '\x161', two = '\x101\x102', oct = '\777';

	printf("%s %d\n", s, (int)sizeof "\x141\542");
	printf("%x %x %x\n", (unsigned)w[0], (unsigned)w[1], (unsigned)L'\x123456789');
	printf("%x %x %x\n", one, two, oct);
	printf("%x %x\n", u'\x12345', u"\x12345"[0]);
#if '\x161' == 'a' && L'\x123456789' == 0x23456789 && u'\x12345' == 0x2345 && '\541' == 'a'
	puts("#if");
#endif
	return 0;
}
