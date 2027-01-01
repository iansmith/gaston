/* What lldb on a Mac can say of a program of clang and of Apple's linker
   (dwarf5_test.go): more is not asked of one of gaston. */
static __thread int each = 4;

__attribute__((noinline, section("__TEXT,__last"))) static int last(int x)
{
    return x + each; /* line 7 */
}

__attribute__((noinline)) static int first(int x)
{
    return x + each; /* line 12 */
}

int main(void)
{
    return first(each) + last(each) != 16;
}
