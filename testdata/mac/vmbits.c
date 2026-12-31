/* A variable-size member is a GNU extension that clang rejects. Check
 * the target's alignment rules after the size becomes dynamic. */
void putl(long);

static void layout(int n)
{
	struct gap { char a[n]; int : 0; char d; };
#pragma pack(push, 1)
	struct limited { char a[n]; int x : 3; int y : 3 __attribute__((aligned(16))); char d; };
#pragma pack(pop)
	struct limited v;
	v.x = 2;
	v.y = 3;
	putl(_Alignof(struct gap));
	putl(sizeof(struct gap));
	putl(sizeof(v));
	putl(v.x + 10 * v.y);
}

int main(void)
{
	layout(3);
	layout(5);
	return 0;
}
