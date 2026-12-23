/* Reaching the closing brace of main, or a bare return, exits with 0. */
int seven(void) { return 7; }

void main(void) {
    if (seven() == 0)
        return;
    seven();
}
