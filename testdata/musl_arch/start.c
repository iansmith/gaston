/* The _start shim: p is the kernel's initial stack (argc, argv, envp, auxv)
 * and the C code runs on a 16-byte aligned stack at or below it. */
#include "util.h"
#include "crt_arch.h"

#define AT_PAGESZ 6
#define AT_ENTRY 9

void _init(void);
void _fini(void);
void _start(void);

void _start_c(long *p)
{
	int argc = (int)p[0];
	char **argv = (char **)(p + 1);
	char **envp = argv + argc + 1;
	long *auxv;
	int i;
	_Alignas(16) char local[16];

	check("p aligned", (long)p & 15, 0);
	check("stack below p", (long)local < (long)p, 1);
	check("stack near p", (long)p - (long)local < 65536, 1);
	check("local aligned", (long)local & 15, 0);
	put("argc ");
	put_long(argc);
	put("\n");
	for (i = 1; i < argc; i++) {
		put("arg ");
		put(argv[i]);
		put("\n");
	}
	check("argv terminated", argv[argc] == 0, 1);
	for (i = 0; envp[i]; i++) {
		put("env ");
		put(envp[i]);
		put("\n");
	}
	auxv = (long *)(envp + i + 1);
	for (i = 0; auxv[i]; i += 2) {
		if (auxv[i] == AT_PAGESZ) check("pagesz", auxv[i + 1] >= 4096, 1);
		if (auxv[i] == AT_ENTRY) check("entry", auxv[i + 1] == (long)_start, 1);
	}
	_init();
	_fini();
	put("init/fini ok\n");
	__syscall1(SYS_exit_group, failures ? 1 : argc);
}
