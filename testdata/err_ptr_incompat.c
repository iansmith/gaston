/* err_ptr_incompat.cm — assigning int* to char* draws a warning */
void main(void) {
    int x;
    int *p;
    char *s;
    x = 1;
    p = &x;
    s = p;    /* WARNING: int* assigned to char* */
}
