/* Constructors and destructors: by priority, then in link order; destructors
 * in the reverse order. */
int printf(const char *, ...);

static int ran;

__attribute__((constructor)) static void plain(void) { printf("plain %d\n", ++ran); }
static void __attribute__((__constructor__(200))) c200(void) { printf("200 %d\n", ++ran); }
static void c65535(void) __attribute__((constructor(65535)));
static void c65535(void) { printf("65535 %d\n", ++ran); }
__attribute__((destructor)) void bye(void) { printf("bye\n"); }
__attribute__((destructor(1000))) static void bye1000(void) { printf("bye 1000\n"); }
/* one function may be both */
void both(void) __attribute__((constructor(0x12c), destructor(300)));
void both(void) { printf("both\n"); }
/* two entries for one function make no sense: the declarations are merged */
void once(void) __attribute__((constructor));
void once(void) __attribute__((constructor));
void once(void) { printf("once\n"); }
/* a declaration alone makes no entry */
void elsewhere(void) __attribute__((constructor));

int main(void)
{
	printf("main %d\n", ran);
	return 0;
}
