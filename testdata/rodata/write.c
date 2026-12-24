// One write through a cast, at the place the test puts in for TARGET. To a
// const object it kills the program with SIGSEGV; to another it is seen.
// No header: the object also links with the C library of the host.
long write(int, const void *, unsigned long);

struct pt { int x, y; };
struct cm { const int k; int v; };
int target;
void fn(void) {}

const int c_scalar = 7;
static const int c_static = 8;
const int c_tent;
const int c_arr[3] = {1, 2, 3};
const struct pt c_struct = {1, 2};
volatile const int cv_scalar = 10;
int *const cp_obj = &target;
const char *const c_strs[] = {"a", "bb"};
void (*const c_fn)(void) = fn;
const int *cl_ptr = (const int[]){1, 2, 3};
const int c_named __attribute__((section("named"))) = 13;
const char *literal = "literal";

int m_scalar = 1;
int m_zero;
struct cm m_const_member = {1, 2};
int *cl_mut = (int[]){4, 5, 6};
int m_named __attribute__((section("mutable"))) = 4;
const int *p_to_const = &c_scalar;

// The linker's names for the ends of a section with the name of an identifier.
extern const int __start_named[], __stop_named[];
extern int __start_mutable[], __stop_mutable[];

static void say(const char *s) {
	unsigned long n = 0;
	while (s[n]) {
		n++;
	}
	write(1, s, n);
}

int main(void) {
	static const int l_static = 20;
	static const char *const l_static_strs[] = {"p", "q"};
	static int l_mut = 22;
	// Through volatile objects: a compiler may take two names for two places.
	volatile unsigned long named = (unsigned long)&c_named, mutable = (unsigned long)&m_named;
	if ((unsigned long)__start_named != named || (unsigned long)__stop_named != named + sizeof c_named
		|| (unsigned long)__start_mutable != mutable || (unsigned long)__stop_mutable != mutable + sizeof m_named) {
		say("section ends are wrong\n");
	}
	if (c_scalar + c_static + c_tent + c_arr[2] + c_struct.y + cv_scalar + *cp_obj + c_strs[1][1] + cl_ptr[2] + c_named
		+ literal[0] + l_static + l_static_strs[1][0] != 7 + 8 + 0 + 3 + 2 + 10 + 0 + 'b' + 3 + 13 + 'l' + 20 + 'q' || c_fn != fn
		|| l_mut + m_scalar + m_zero + m_const_member.v + cl_mut[1] + m_named + *p_to_const != 22 + 1 + 0 + 2 + 5 + 4 + 7) {
		say("values are wrong\n");
	}
	say("before\n");
	volatile char *p = (char *)TARGET;
	*p = *p + 1;
	say(*p == *(volatile char *)TARGET ? "after\n" : "the write is not seen\n");
	return 0;
}
