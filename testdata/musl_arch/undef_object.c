/* Both uses, from code and from an initializer, need the definitions. */
extern int used_in_code;
extern int used_in_data;
int *ptr = &used_in_data;

void _start_c(long *p) { used_in_code = 1; }
