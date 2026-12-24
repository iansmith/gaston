/* Character constants of more than one character: the tags of old file
 * formats and of the Macintosh. The value is the implementation's; gcc's has
 * eight bits of each character, the last one lowest, in an int. */
#include <stdio.h>

#define TAG(a, b, c, d) ((a) << 24 | (b) << 16 | (c) << 8 | (d))

#if 'ab' != 24930 || 'abcd' != 1633837924 || 'RIFF' != 0x52494646
#error the preprocessor has other values
#endif
#if '\377\377\377\377' != -1 || '\377\377' != 65535 || 'abcdef' != 'cdef'
#error the preprocessor has other values
#endif

static const char *kind(int tag)
{
	switch (tag) {
	case 'RIFF': return "riff";
	case 'TEXT': return "text";
	case 'ab':   return "ab";
	}
	return "unknown";
}

int main(void)
{
	printf("%d %d %d %d\n", 'ab', 'abc', 'abcd', 'a\0');
	printf("%d %d %d %d\n", '\377a', 'a\377', '\377\377', '\377\377\377\377');
	printf("%d %d %d\n", '\0a', '\x80\x80\x80\x80', '\200abc');
	printf("%d %d %d\n", (int)sizeof('ab'), '\'"', '"\'');
	printf("%d %d %d\n", '\\n', '\n\n', 'abcdef');
	printf("%d %d %d\n", L'ab', L'a', '\377');
	printf("%s %s %s\n", kind(TAG('R', 'I', 'F', 'F')), kind('TEXT'), kind('a' << 8 | 'b'));
	printf("%d\n", 'RIFF' == TAG('R', 'I', 'F', 'F'));
	return 0;
}
