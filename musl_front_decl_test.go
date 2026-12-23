package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// muslFrontDeclFiles is the musl file list driven by the M2 "declarators and
// types" front-end work. Paths are relative to musl/src.
const muslFrontDeclFiles = `
ldso/__dlsym.c ldso/dlclose.c ldso/dlerror.c ldso/dlinfo.c ldso/dlopen.c ldso/dlsym.c
ldso/tlsdesc.c malloc/calloc.c malloc/libc_calloc.c malloc/replaced.c
malloc/mallocng/*.c malloc/oldmalloc/*.c
network/dn_comp.c network/dn_expand.c network/dn_skipname.c network/getnameinfo.c
network/lookup_name.c network/ns_parse.c network/res_init.c network/res_mkquery.c
network/res_query.c network/res_querydomain.c network/res_send.c network/res_state.c
time/__secs_to_tm.c time/__tm_to_secs.c time/__tz.c time/gmtime.c time/gmtime_r.c
time/localtime.c time/localtime_r.c time/mktime.c time/strftime.c time/timegm.c time/wcsftime.c
network/getservbyname_r.c process/execl.c process/execle.c process/execlp.c
aio/aio.c aio/aio_suspend.c aio/lio_listio.c linux/setgroups.c process/system.c stdio/popen.c
crypt/crypt_des.c crypt/encrypt.c misc/ioctl.c network/getifaddrs.c network/if_nameindex.c
stdio/fmemopen.c stat/fstatat.c search/lsearch.c stdio/open_memstream.c stdio/open_wmemstream.c
linux/fanotify.c dirent/scandir.c internal/vdso.c ldso/dl_iterate_phdr.c env/__libc_start_main.c
exit/exit.c thread/pthread_cancel.c process/posix_spawn.c thread/sem_open.c
fcntl/open.c fcntl/openat.c legacy/ulimit.c linux/ptrace.c locale/strfmon.c misc/syscall.c
mq/mq_open.c fcntl/fcntl.c linux/prctl.c linux/clone.c mman/mremap.c ipc/semctl.c
`

// TestMuslFrontDeclFiles compiles the list above through object generation and
// fails for each file that does not make it. Opt-in: MUSL_FRONT_DECL=1, with
// the vendored musl/ tree present.
func TestMuslFrontDeclFiles(t *testing.T) {
	if os.Getenv("MUSL_FRONT_DECL") == "" {
		t.Skip("set MUSL_FRONT_DECL=1 to compile the musl declarator file list")
	}
	includes := []string{
		"musl/arch/aarch64", "musl/arch/generic", "musl/src/include", "musl/src/internal",
		"third-party/musl/overlay/generated", "musl/include",
	}
	pass, total := 0, 0
	for _, pat := range strings.Fields(muslFrontDeclFiles) {
		files, err := filepath.Glob(filepath.Join("musl/src", pat))
		if err != nil || len(files) == 0 {
			t.Fatalf("no file matches %s (err %v)", pat, err)
		}
		for _, f := range files {
			total++
			if class := compileOneForBucket(f, includes, []string{"_XOPEN_SOURCE=700"}); class != "" {
				t.Errorf("%s: %s", f, class)
			} else {
				pass++
			}
		}
	}
	fmt.Printf("musl declarator list: %d/%d compile\n", pass, total)
}
