/* __set_thread_area writes tpidr_el0 and __get_tp reads it back. */
typedef unsigned long uintptr_t; /* pthread_arch.h expects it declared */
#include "util.h"
#include "pthread_arch.h"

int __set_thread_area(void *);

static char area[64];

void _start_c(long *p)
{
	check("set returns", __set_thread_area(area), 0);
	check("get", __get_tp() == (uintptr_t)area, 1);
	check("set high", __set_thread_area((void *)0x7123456789abcdef), 0);
	check("get high", (long)__get_tp(), 0x7123456789abcdef);
	check("set zero", __set_thread_area(0), 0);
	check("get zero", (long)__get_tp(), 0);
	check("gap", GAP_ABOVE_TP, 16);
#ifndef TLS_ABOVE_TP
	check("TLS_ABOVE_TP", 0, 1);
#endif
	finish();
}
