/* The integer helpers print the most negative long, which has no positive
 * counterpart. */
void output(long);
void __stdio_print_long(long);

int main(void) {
    output(-9223372036854775807L - 1);
    output(0);
    __stdio_print_long(-9223372036854775807L - 1);
    return 0;
}
