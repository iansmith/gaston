/* A nested function that is called when its enclosing function has been entered
   again: its variables are those of an outer activation, not of the innermost.
   It is reached by its address, for which macOS has no way. */
int reached;

__attribute__((noinline)) static void stop(void) { reached++; }

static int walk(int n, int (*call)(int))
{
    int mine = n * 100;
    int line[n + 1];
    int self(int k)
    {
        int (*whole)[n + 1] = &line;
        stop(); /* n 2, mine 200, line has 3 elements */
        return k + mine + (*whole)[n];
    }
    line[n] = n;
    if (n == 0)
        return call(7);
    return walk(n - 1, n == 2 ? self : call);
}

int main(void)
{
    return walk(4, 0) != 209;
}
