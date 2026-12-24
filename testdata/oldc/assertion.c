/* Assertions, System V's way to ask what the program is compiled for:
 * "#assert machine(vax)" makes an answer true, "#if #machine(vax)" asks.
 * gcc keeps them, with the answers linux, unix and posix for "system". */
#include <stdio.h>

#define vax microvax /* neither predicates nor answers are macros */
#define cpu chip

#if #system(linux) && #system(unix) && #system(posix) && #system
#define SYSTEM "linux, unix, posix"
#else
#define SYSTEM "unknown"
#endif

#if #system(vms) || #cpu || #machine(vax)
#error not asserted
#endif

#assert cpu(vax)
#assert cpu(pdp 11)
#assert machine(vax)

#if #cpu(vax) && #cpu(pdp   11) && !#cpu(pdp11) && !#chip(vax) && #cpu
#define CPU "vax or pdp 11"
#else
#define CPU "unknown"
#endif

#unassert cpu(vax)
#if #cpu(vax)
#error still a vax
#elif #cpu(pdp 11)
#define LEFT "pdp 11"
#else
#define LEFT "nothing"
#endif

#unassert cpu
#unassert machine(pdp) /* not asserted: no matter */

#if #cpu(pdp 11) || #cpu
#error still a cpu
#endif

#if #machine(vax) ? 1 : 0
#define MACHINE "vax"
#else
#define MACHINE "unknown"
#endif

int main(void)
{
	printf("system: %s\n", SYSTEM);
	printf("cpu: %s, then %s\n", CPU, LEFT);
	printf("machine: %s\n", MACHINE);
	return 0;
}
