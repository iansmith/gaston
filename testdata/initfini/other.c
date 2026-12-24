/* The second object file of order.c. */
#include <stdio.h>

int other_ready;

__attribute__((constructor)) static void other(void) { printf("constructor other %d\n", other_ready++); }
__attribute__((constructor(101))) static void other_earliest(void) { printf("constructor other 101 %d\n", other_ready++); }
__attribute__((destructor)) static void other_last(void) { printf("destructor other %d\n", other_ready++); }
__attribute__((destructor(101))) static void other_latest(void) { printf("destructor other 101 %d\n", other_ready++); }
