/* err_ptr_int.cm — assigning a non-zero integer to a pointer draws a warning */
void main(void) {
    int *p;
    p = 42;   /* WARNING: non-zero integer assigned to pointer */
}
