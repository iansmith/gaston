/* __builtin_trap ends the process with SIGTRAP, as under gcc. */
int main(void) {
    __builtin_trap();
    return 0;
}
