/* "extern" in a block declares the object of the file, with the linkage that
   a visible declaration of the file gives it (C11 6.2.2p4), and its name is
   in scope in that block only: other blocks declare it again, or see what
   the file declares. */
int printf(const char *, ...);
static int hid = 10; /* internal linkage, which the blocks below keep */
int shared;
int arr[3];
int grid[2][2];
static int twice(void) { return 2; }
int (*call)(void) = twice;
static int first(void) {
	extern int shared, arr[3], grid[2][2];
	extern int hid;
	extern int (*call)(void);
	shared = 1;
	arr[1] = 5;
	grid[1][1] = arr[1] + 1;
	{
		int shared = 100; /* hides the object of the file */
		{
			extern int shared; /* and this is that object again */
			shared += 2;
		}
		hid += shared;
	}
	return shared * 1000 + hid + call();
}
static int second(void) {
	int hid = 1;
	{
		extern int later;
		later += hid + 6;
	}
	return hid;
}
int later = 30;
static int third(void) {
	extern int later;
	return later + shared + arr[1] + grid[1][1] + (int)sizeof arr;
}
int main(void) {
	printf("%d\n", first());
	printf("%d\n", second());
	printf("%d %d\n", third(), hid);
	return 0;
}
