// Universal character names (C11 6.4.3) in string literals, character
// constants and identifiers. universal_names.want is what gcc 13 prints.
#include <stdio.h>

extern int café;
int 😀(int);
int naïve\u0024(void);

#define \u00e9t\u00e9 40
#define STR(x) #x
#define XSTR(x) STR(x)
#define PASTE(a, b) a##b

static void bytes(const char *what, const char *s, int n)
{
	printf("%s:", what);
	for (int i = 0; i < n; i++)
		printf(" %02x", (unsigned char)s[i]);
	printf("\n");
}

#define BYTES(what, lit) bytes(what, (const char *)(lit), (int)sizeof(lit))

struct point { int \u00e5; int å2; };

int main(void)
{
	// Narrow strings: UTF-8, of one to four bytes, next to other escapes
	// and to the characters themselves.
	BYTES("narrow", "\u0024\u0040\u0060|\u00e9|\u2126|\U0001F600|\U0010FFFF");
	BYTES("mixed", "a\u00e9\xe9\351é\n");
	BYTES("u8", u8"\u00df\U0001d11e");
	BYTES("joined", "\u00e9" "t" "\u00e9");
	BYTES("digits", "\u00e91\U000000e9f");
	// Wide strings: one element for a character, but two 16-bit ones for a
	// character above U+FFFF.
	BYTES("L", L"\u00e9\U0001F600é😀\xe9");
	BYTES("U", U"\u2126\U0010FFFF");
	BYTES("u", u"\u00e9\U0001F600é😀\xffff");
	BYTES("joined wide", L"a" "\u00e9" L"\U0001F600");
	BYTES("joined u", "\U0001F600" u"b");
	printf("sizes: %d %d %d %d\n", (int)sizeof "\u00e9", (int)sizeof u"\U0001F600", (int)sizeof U"\U0001F600",
		(int)sizeof L"\u00e9");

	// Character constants.
	printf("narrow constants: %d %d %d %d %d %d\n", '\u00e9', 'é', '\u0024', '\u2126', 'ab', 'abcd');
	printf("long constants: %d %d %d\n", 'abcde', '\U0001F600', '\xff\xff\xff\xff');
	printf("one byte: %d %d %d\n", '\xff', '\377', '\x41');
	printf("wide constants: %x %x %x %x %x %x\n", L'\u00e9', L'é', u'\u00e9', U'\U0001F600', L'\U0010FFFF', u'\uffff');
	printf("too long: %x %x %x %x\n", L'ab', u'\U0001F600', u'😀', U'ab');
	printf("types: %d %d %d %d\n", (int)sizeof 'a', (int)sizeof L'a', (int)sizeof u'a', (int)sizeof U'a');
	printf("kinds: %d %d %d %d\n", _Generic('a', int: 1, default: 0), _Generic(L'a', unsigned: 1, default: 0),
		_Generic(u'a', unsigned short: 1, default: 0), _Generic(U'a', unsigned: 1, default: 0));
	printf("signs: %d %d %d %d\n", 'a' - 98 < 0, L'a' - 98 < 0, u'a' - 98 < 0, U'a' - 98 < 0);
	switch (0xe9) {
	case L'\u00e9':
		printf("case L\n");
	}

	// Identifiers: the name and the character are one spelling.
	int \u00e9 = 1, b\u00e9b\U000000e9 = 2, $x = 3, a\u0300 = 4, \U0001F600x = 5;
	é += 10;
	printf("identifiers: %d %d %d %d %d\n", \u00e9, bébé, \u0024x, à, 😀x);
	printf("other files: %d %d %d %d\n", caf\u00e9, \U0001f600(1), 😀(2), naïve$());
	struct point p = {.å = 1, .\u00e52 = 2};
	printf("members: %d %d\n", p.\u00E5, p.å2);
	goto \u00e9nd;
énd:
	// Macros.
	printf("macros: %d %d %s %s %d\n", été, \u00e9t\u00e9, XSTR(été), STR(a\u00e9), PASTE(ét, \u00e9));
	BYTES("stringified", STR(\u00e9 é "\u00e9"));
#if '\u00e9' == 50089 && L'\u00e9' == 0xe9 && u'\u00e9' == 233 && '\u0024' == 36 && defined \u00e9t\u00e9 && été == 40
	printf("#if: yes\n");
#endif
#if u'\U0001F600' == 0xDE00 && U'\U0001F600' == 0x1F600 && L'\U0001F600' == 0x1F600 && u'😀' == 0xDE00 && '\U0001F600' == -257976192
	printf("#if with two elements of 16 bits: yes\n");
#endif
#ifdef \u00e9t\u00e9
	printf("#ifdef: yes\n");
#endif
#undef été
#ifndef \u00e9t\u00e9
	printf("#undef: yes\n");
#endif
	printf("%s\n", __func__);
	return 0;
}
