/* A debugger stops at every instruction of these functions and has to find
   main and its registers behind each (dwarf5_test.go). Each has another kind
   of frame. Nothing of a C library is used. */
int sink;

int plain(int a)
{
    if (a > 5)
        return sink;
    sink += a;
    return sink + 1;
}

/* Taken from the stack pointer in two instructions. */
int large(int a)
{
    char room[5000];
    room[a] = a;
    return room[a];
}

int moving(int n)
{
    int room[n];
    room[n - 1] = plain(n);
    return room[n - 1];
}

int aligned(int a)
{
    _Alignas(64) int room[4];
    room[a & 3] = plain(a);
    return room[a & 3];
}

/* Saves the registers around the statement. */
int saves(int a)
{
    __asm__("mov x19, #1\n\tmov x28, #2\n\tfmov d8, #1.0\n\tadd %w0, %w0, w19" : "+r"(a) : : "x19", "x28", "d8");
    return a;
}

int saves_aligned(int a)
{
    _Alignas(32) int room[2];
    room[0] = a;
    __asm__("mov x20, #1\n\tadd %w0, %w0, w20" : "+r"(room[0]) : : "x20");
    return room[0];
}

int __attribute__((section(".text.other"))) elsewhere(int a)
{
    return plain(a) + 1;
}

_Complex double divided(_Complex double a, _Complex double b) { return a / b; }

int main(void)
{
    plain(1);
    large(2);
    moving(4);
    aligned(5);
    saves(6);
    saves_aligned(7);
    elsewhere(8);
    divided(3, 4);
    return 0;
}
