/* The plug-in of dyn.h. What it does not define is the program's
   (host_callback, host_value) and the two libraries'. */
#include "dyn.h"

static int runs;

__attribute__((visibility("hidden"))) int plugin_hidden(void) { return 1; }

__attribute__((constructor)) static void plugin_setup(void) { inner_note('p'); }

/* When the program closes the plug-in, not when the program ends. */
__attribute__((destructor)) static void plugin_done(void) { printf("plug-in: done after %d runs\n", runs); }

int plugin_run(int x)
{
	runs++;
	return host_callback(x) + outer_twice(x) + host_value + plugin_hidden();
}

int *plugin_address(void) { return &host_value; }
