/* Every __syscallN arity, with calls whose result depends on each argument. */
#include "util.h"

#define SYS_openat 56
#define SYS_close 57
#define SYS_pread64 67
#define SYS_pwrite64 68
#define SYS_readv 65
#define SYS_getpid 172
#define SYS_getppid 173
#define SYS_kill 129
#define SYS_munmap 215
#define SYS_mremap 216
#define SYS_mmap 222
#define SYS_memfd_create 279

#define EBADF 9
#define EINVAL 22
#define ESRCH 3
#define PAGE 4096

void _start_c(long *p)
{
	long pid, fd, r;
	char out[8];
	char *a, *b, *m;

	/* 0 */
	pid = __syscall0(SYS_getpid);
	check("getpid positive", pid > 0, 1);
	check("getpid stable", __syscall0(SYS_getpid), pid);
	check("getppid differs", __syscall0(SYS_getppid) != pid, 1);

	/* 1: errors come back as -errno */
	check("close(-1)", __syscall1(SYS_close, -1), -EBADF);

	/* 2: a valid signal number 0 succeeds, an invalid one does not */
	check("kill(pid,0)", __syscall2(SYS_kill, pid, 0), 0);
	check("kill(pid,1000)", __syscall2(SYS_kill, pid, 1000), -EINVAL);
	fd = __syscall2(SYS_memfd_create, (long)"t", 0);
	check("memfd_create", fd > 2, 1);

	/* 4: pwrite64/pread64 use fd, buffer, length and offset */
	check("pwrite", __syscall4(SYS_pwrite64, fd, (long)"abcdef", 6, PAGE), 6);
	out[0] = out[1] = out[2] = out[3] = '.';
	check("pread", __syscall4(SYS_pread64, fd, (long)out, 3, PAGE + 2), 3);
	check("pread data", out[0] == 'c' && out[1] == 'd' && out[2] == 'e' && out[3] == '.', 1);

	/* 6: the file offset is the sixth argument */
	m = (char *)__syscall6(SYS_mmap, 0, PAGE, 3, 1, fd, PAGE);
	check("mmap file", (long)m > 0, 1);
	check("mmap offset", m[0] == 'a' && m[5] == 'f' && m[6] == 0, 1);
	check("mmap bad offset", __syscall6(SYS_mmap, 0, PAGE, 3, 1, fd, 1), -EINVAL);
	m[0] = 'Z';
	__syscall4(SYS_pread64, fd, (long)out, 1, PAGE);
	check("mmap shared", out[0], 'Z');

	/* 5: move one page to a caller-chosen address (fifth argument) */
	a = (char *)__syscall6(SYS_mmap, 0, 2 * PAGE, 3, 0x22, -1, 0);
	check("mmap anon", (long)a > 0, 1);
	a[0] = 'Q';
	b = a + PAGE;
	r = __syscall5(SYS_mremap, (long)a, PAGE, PAGE, 3, (long)b);
	check("mremap target", r == (long)b, 1);
	check("mremap data", b[0], 'Q');

	/* 3 is exercised by all output above; check its result too */
	check("write len 0", __syscall3(SYS_write, 1, (long)"x", 0), 0);
	check("write bad fd", __syscall3(SYS_write, -1, (long)"x", 1), -EBADF);

	/* exit status reaches the parent */
	__syscall1(SYS_exit_group, failures ? 1 : 42);
}
