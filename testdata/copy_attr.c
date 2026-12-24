// __attribute__((copy(name))) gives a declaration the attributes that the
// declarations of another function or variable have had so far: here the
// ones that can be seen when the program runs. A constructor and a
// destructor with their priorities, the alignment of objects and functions,
// a cleanup function, and that a function does not return.
int printf(const char *, ...);
void exit(int);

void first(void) __attribute__((constructor(200)));
void last(void) __attribute__((destructor(200)));
void also_first(void) __attribute__((copy(first)));
void also_last(void) __attribute__((copy(last)));
void first(void) { printf("first\n"); }
void also_first(void) { printf("also first\n"); }
void last(void) { printf("last\n"); }
void also_last(void) { printf("also last\n"); }

// Later attributes of the original are not copied, earlier ones of the copy stay.
void early(void) __attribute__((constructor(300)));
void both(void) __attribute__((destructor(300)));
void both(void) __attribute__((copy(early)));
void early(void) { printf("early\n"); }
void both(void) { printf("both\n"); }

int wide __attribute__((aligned(64))) = 1;
char pad = 1;
int as_wide __attribute__((copy(wide))) = 2;
char pad2 = 2;
int more __attribute__((aligned(128), copy(wide))) = 3;
char pad3 = 3;
extern int twice __attribute__((aligned(32)));
extern int twice __attribute__((copy(wide)));
int twice = 4;
static int chain __attribute__((copy(as_wide))) = 5;
typedef int wide_int __attribute__((copy(wide)));
struct holder { char c; wide_int w; };

void spaced(void) __attribute__((aligned(256)));
void like_spaced(void) __attribute__((copy(spaced)));
void spaced(void) { }
void like_spaced(void) { }

void bye(int *p) { printf("bye %d\n", *p); }

void stop(void) __attribute__((noreturn));
void stop_too(void) __attribute__((copy(stop)));
void stop(void) { exit(0); }
void stop_too(void) { printf("stop\n"); stop(); }

int value(int n) {
	if (n > 0)
		return n;
	stop_too(); // no return after it, and no warning
}

int main(void) {
	printf("main\n");
	printf("%d %d %d %d %d\n", (int)((unsigned long)&wide % 64), (int)((unsigned long)&as_wide % 64),
		(int)((unsigned long)&more % 128), (int)((unsigned long)&twice % 64), (int)((unsigned long)&chain % 64));
	printf("%d %d %d %d %d\n", (int)_Alignof(wide), (int)_Alignof(as_wide), (int)_Alignof(more), (int)_Alignof(twice), (int)_Alignof(chain));
	printf("%d %d %d\n", (int)_Alignof(wide_int), (int)sizeof(struct holder), (int)_Alignof(struct holder));
	printf("%d %d\n", (int)((unsigned long)spaced % 256), (int)((unsigned long)like_spaced % 256));
	{
		int a __attribute__((cleanup(bye))) = 1;
		int b __attribute__((copy(a))) = 2;
		{
			int a = 3; // not the one with the cleanup
			int c __attribute__((copy(a))) = 4;
			static int s __attribute__((copy(wide)));
			int d __attribute__((copy(wide))) = 5;
			printf("%d %d %d %d\n", a + c, (int)((unsigned long)&s % 64), (int)((unsigned long)&d % 64), (int)_Alignof(d));
		}
		int e __attribute__((copy(b))) = 6;
	}
	printf("%d\n", value(1));
	return value(0);
}
