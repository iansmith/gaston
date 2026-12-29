package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// maclayout_test.go: what the headers of the SDK of macOS say, read by gaston
// and by clang (GAST-147).
//
// That a header compiles without a message does not say that it was read as
// clang reads it: a #pragma pack that is passed over, or the other branch of
// an #if, gives a structure of another size, and a program that is wrong
// only when it runs. So each group below is a program that prints the size
// and the alignment of the types of some headers, where their members are,
// and what their constants are, and gaston's prints what clang's prints.

// macLayout is the headers of one such program and what it prints of them.
type macLayout struct {
	name    string
	headers string // of the SDK, by spaces
	types   string // by ';', each "type" or "type: member member"
	consts  string // macros that are whole numbers, by spaces
}

var macLayouts = []macLayout{
	{"stdc", "stddef.h stdint.h stdarg.h limits.h stdio.h stdlib.h string.h time.h wchar.h wctype.h locale.h setjmp.h signal.h math.h fenv.h float.h errno.h inttypes.h ctype.h assert.h",
		`size_t; ptrdiff_t; wchar_t; max_align_t; va_list; intmax_t; uintmax_t; intptr_t; int_fast8_t; int_fast16_t; int_fast32_t; int_least64_t;
		 FILE: _p _r _w _flags _file _bf _lbfsize _cookie _offset; fpos_t; div_t: quot rem; ldiv_t: quot rem; lldiv_t: quot rem;
		 time_t; clock_t; struct tm: tm_sec tm_year tm_isdst tm_gmtoff tm_zone; struct timespec: tv_sec tv_nsec;
		 mbstate_t; wint_t; wctype_t; struct lconv: decimal_point int_curr_symbol; jmp_buf; sigjmp_buf; sig_atomic_t; sigset_t;
		 float_t; double_t; fenv_t; fexcept_t; imaxdiv_t: quot rem`,
		`CHAR_BIT CHAR_MIN CHAR_MAX SCHAR_MIN UCHAR_MAX SHRT_MAX INT_MIN INT_MAX UINT_MAX LONG_MIN LONG_MAX LLONG_MAX MB_LEN_MAX PATH_MAX NAME_MAX PIPE_BUF
		 OPEN_MAX SSIZE_MAX INT8_MIN INT16_MAX INT32_MIN INT64_MAX UINT32_MAX INTPTR_MAX INTMAX_MIN PTRDIFF_MAX SIG_ATOMIC_MAX WCHAR_MIN WCHAR_MAX WINT_MAX
		 BUFSIZ EOF FOPEN_MAX FILENAME_MAX L_tmpnam TMP_MAX SEEK_SET SEEK_CUR SEEK_END _IOFBF _IOLBF _IONBF RAND_MAX EXIT_SUCCESS EXIT_FAILURE CLOCKS_PER_SEC
		 CLOCK_REALTIME CLOCK_MONOTONIC CLOCK_UPTIME_RAW LC_ALL LC_COLLATE LC_CTYPE LC_NUMERIC SIGINT SIGILL SIGABRT SIGFPE SIGSEGV SIGTERM SIGKILL SIGBUS
		 SIGUSR1 SIGCHLD SIGPIPE NSIG SIG_BLOCK SIG_SETMASK SA_SIGINFO SA_RESTART SA_ONSTACK SIGSTKSZ MINSIGSTKSZ FP_NAN FP_INFINITE FP_ZERO FP_NORMAL
		 FP_SUBNORMAL FP_ILOGB0 MATH_ERRNO MATH_ERREXCEPT math_errhandling FE_INEXACT FE_DIVBYZERO FE_INVALID FE_OVERFLOW FE_ALL_EXCEPT FE_TONEAREST
		 FE_TOWARDZERO FE_UPWARD FLT_EVAL_METHOD FLT_RADIX DBL_MANT_DIG LDBL_MANT_DIG DBL_MAX_EXP DECIMAL_DIG EPERM ENOENT EINTR EIO EBADF EAGAIN
		 EWOULDBLOCK ENOMEM EACCES EEXIST EINVAL ENOSPC EPIPE EDOM ERANGE EDEADLK ENAMETOOLONG ENOSYS ENOTEMPTY EINPROGRESS ETIMEDOUT ECONNREFUSED EILSEQ
		 EOVERFLOW ELAST __DARWIN_C_LEVEL __DARWIN_UNIX03 __DARWIN_64_BIT_INO_T __DARWIN_ONLY_64_BIT_INO_T __DARWIN_VERS_1050 _POSIX_C_SOURCE __STDC_WANT_LIB_EXT1__`},
	{"files", "sys/types.h sys/stat.h fcntl.h unistd.h dirent.h sys/mman.h sys/mount.h sys/ioctl.h termios.h sys/uio.h sys/time.h sys/resource.h sys/wait.h sys/utsname.h pwd.h grp.h glob.h regex.h sys/select.h poll.h",
		`off_t; pid_t; uid_t; gid_t; mode_t; dev_t; ino_t; nlink_t; ssize_t; blkcnt_t; blksize_t; id_t; useconds_t; suseconds_t;
		 struct stat: st_dev st_mode st_nlink st_ino st_uid st_gid st_rdev st_atimespec st_mtimespec st_ctimespec st_birthtimespec st_size st_blocks st_blksize st_flags st_gen;
		 struct flock: l_start l_len l_pid l_type l_whence; struct dirent: d_ino d_seekoff d_reclen d_namlen d_type d_name;
		 struct statfs: f_bsize f_iosize f_blocks f_bfree f_fsid f_owner f_type f_flags f_fstypename f_mntonname f_mntfromname;
		 struct winsize: ws_row ws_col ws_xpixel ws_ypixel; struct termios: c_iflag c_oflag c_cflag c_lflag c_cc c_ispeed c_ospeed;
		 struct iovec: iov_base iov_len; struct timeval: tv_sec tv_usec; struct itimerval: it_interval it_value;
		 struct rusage: ru_utime ru_stime ru_maxrss ru_nivcsw; struct rlimit: rlim_cur rlim_max; struct utsname: sysname nodename release version machine;
		 struct passwd: pw_name pw_passwd pw_uid pw_gid pw_change pw_class pw_gecos pw_dir pw_shell pw_expire; struct group: gr_name gr_passwd gr_gid gr_mem;
		 glob_t: gl_pathc gl_matchc gl_offs gl_flags gl_pathv; regex_t: re_magic re_nsub re_endp re_g; regmatch_t: rm_so rm_eo;
		 fd_set: fds_bits; struct pollfd: fd events revents`,
		`O_RDONLY O_WRONLY O_RDWR O_ACCMODE O_NONBLOCK O_APPEND O_CREAT O_TRUNC O_EXCL O_NOCTTY O_DIRECTORY O_CLOEXEC O_NOFOLLOW O_SYMLINK O_EVTONLY
		 F_DUPFD F_GETFD F_SETFD F_GETFL F_SETFL F_GETLK F_SETLK F_SETLKW F_DUPFD_CLOEXEC F_FULLFSYNC F_NOCACHE FD_CLOEXEC F_RDLCK F_WRLCK F_UNLCK AT_FDCWD
		 AT_SYMLINK_NOFOLLOW S_IFMT S_IFIFO S_IFCHR S_IFDIR S_IFBLK S_IFREG S_IFLNK S_IFSOCK S_IRWXU S_IRUSR S_IWUSR S_IXUSR S_IRWXG S_IRWXO S_ISUID S_ISGID
		 S_ISVTX UF_NODUMP UF_HIDDEN STDIN_FILENO STDERR_FILENO R_OK W_OK X_OK F_OK _SC_ARG_MAX _SC_CLK_TCK _SC_OPEN_MAX _SC_PAGESIZE _SC_NPROCESSORS_CONF
		 _SC_NPROCESSORS_ONLN _SC_PHYS_PAGES _PC_NAME_MAX _PC_PATH_MAX _POSIX_VERSION _POSIX2_VERSION _XOPEN_VERSION DT_UNKNOWN DT_DIR DT_REG DT_LNK MAXNAMLEN
		 PROT_NONE PROT_READ PROT_WRITE PROT_EXEC MAP_SHARED MAP_PRIVATE MAP_FIXED MAP_ANON MAP_ANONYMOUS MAP_JIT MAP_NORESERVE MS_SYNC MS_ASYNC MADV_DONTNEED
		 MADV_FREE MCL_CURRENT MNT_RDONLY MNT_NOSUID MNT_WAIT MFSTYPENAMELEN MAXPATHLEN TIOCGWINSZ TIOCSWINSZ TIOCGETA TIOCSETA TIOCSCTTY FIONREAD FIONBIO FIOCLEX
		 FIOASYNC NCCS VMIN VTIME VEOF VINTR ICANON ECHO ISIG IEXTEN ICRNL IXON OPOST ONLCR CS8 CSIZE CREAD CLOCAL TCSANOW TCSAFLUSH B9600 B115200 ITIMER_REAL
		 RLIMIT_CPU RLIMIT_DATA RLIMIT_STACK RLIMIT_CORE RLIMIT_NOFILE RLIMIT_AS RLIM_INFINITY RUSAGE_SELF PRIO_PROCESS WNOHANG WUNTRACED WEXITED GLOB_ERR
		 GLOB_NOMATCH GLOB_BRACE REG_EXTENDED REG_ICASE REG_NOSUB REG_NOMATCH FD_SETSIZE NFDBITS POLLIN POLLPRI POLLOUT POLLERR POLLHUP POLLNVAL`},
	{"net", "sys/types.h sys/socket.h sys/un.h netinet/in.h netinet/tcp.h arpa/inet.h netdb.h net/if.h ifaddrs.h sys/event.h",
		`socklen_t; sa_family_t; in_port_t; in_addr_t; struct in_addr: s_addr; struct in6_addr: s6_addr;
		 struct sockaddr: sa_len sa_family sa_data; struct sockaddr_in: sin_len sin_family sin_port sin_addr sin_zero;
		 struct sockaddr_in6: sin6_len sin6_family sin6_port sin6_flowinfo sin6_addr sin6_scope_id; struct sockaddr_storage: ss_len ss_family;
		 struct sockaddr_un: sun_len sun_family sun_path; struct msghdr: msg_name msg_namelen msg_iov msg_iovlen msg_control msg_controllen msg_flags;
		 struct cmsghdr: cmsg_len cmsg_level cmsg_type; struct linger: l_onoff l_linger; struct ip_mreq: imr_multiaddr imr_interface;
		 struct ipv6_mreq: ipv6mr_multiaddr ipv6mr_interface; struct addrinfo: ai_flags ai_family ai_socktype ai_protocol ai_addrlen ai_canonname ai_addr ai_next;
		 struct hostent: h_name h_aliases h_addrtype h_length h_addr_list; struct servent: s_name s_aliases s_port s_proto;
		 struct ifreq: ifr_name ifr_ifru; struct ifaddrs: ifa_next ifa_name ifa_flags ifa_addr ifa_netmask ifa_dstaddr ifa_data;
		 struct kevent: ident filter flags fflags data udata; struct kevent64_s: ident filter flags fflags data udata ext`,
		`AF_UNSPEC AF_UNIX AF_LOCAL AF_INET AF_INET6 AF_ROUTE AF_LINK AF_MAX PF_INET PF_INET6 SOCK_STREAM SOCK_DGRAM SOCK_RAW SOCK_SEQPACKET SOL_SOCKET
		 SO_DEBUG SO_ACCEPTCONN SO_REUSEADDR SO_KEEPALIVE SO_BROADCAST SO_LINGER SO_REUSEPORT SO_SNDBUF SO_RCVBUF SO_RCVTIMEO SO_SNDTIMEO SO_ERROR SO_TYPE
		 SO_NOSIGPIPE SOMAXCONN MSG_OOB MSG_PEEK MSG_DONTROUTE MSG_WAITALL MSG_DONTWAIT MSG_NOSIGNAL SCM_RIGHTS SHUT_RD SHUT_WR SHUT_RDWR IPPROTO_IP
		 IPPROTO_ICMP IPPROTO_TCP IPPROTO_UDP IPPROTO_IPV6 IPPROTO_RAW IP_TOS IP_TTL IP_ADD_MEMBERSHIP IPV6_V6ONLY IPV6_JOIN_GROUP INADDR_ANY
		 INADDR_BROADCAST INADDR_LOOPBACK INADDR_NONE INET_ADDRSTRLEN INET6_ADDRSTRLEN IN_CLASSA_NET IPPORT_RESERVED TCP_NODELAY TCP_MAXSEG TCP_KEEPALIVE
		 TCP_KEEPINTVL TCP_KEEPCNT AI_PASSIVE AI_CANONNAME AI_NUMERICHOST AI_NUMERICSERV AI_ADDRCONFIG AI_V4MAPPED NI_MAXHOST NI_MAXSERV NI_NUMERICHOST
		 NI_NUMERICSERV EAI_AGAIN EAI_NONAME EAI_SERVICE EAI_SYSTEM IFNAMSIZ IF_NAMESIZE IFF_UP IFF_LOOPBACK IFF_RUNNING IFF_MULTICAST SIOCGIFADDR SIOCGIFFLAGS
		 SIOCGIFCONF EVFILT_READ EVFILT_WRITE EVFILT_VNODE EVFILT_PROC EVFILT_SIGNAL EVFILT_TIMER EVFILT_USER EV_ADD EV_DELETE EV_ENABLE EV_ONESHOT EV_CLEAR
		 EV_EOF EV_ERROR NOTE_DELETE NOTE_WRITE NOTE_EXIT NOTE_TRIGGER NOTE_NSECONDS`},
	{"threads", "pthread.h sched.h semaphore.h signal.h spawn.h dlfcn.h sys/sysctl.h",
		`pthread_t; pthread_attr_t: __sig __opaque; pthread_mutex_t: __sig __opaque; pthread_mutexattr_t: __sig __opaque; pthread_cond_t: __sig __opaque;
		 pthread_condattr_t; pthread_rwlock_t: __sig __opaque; pthread_once_t: __sig __opaque; pthread_key_t; struct sched_param: sched_priority; sem_t;
		 struct sigaction: __sigaction_u sa_mask sa_flags; siginfo_t: si_signo si_errno si_code si_pid si_uid si_status si_addr si_value si_band;
		 stack_t: ss_sp ss_size ss_flags; ucontext_t: uc_onstack uc_sigmask uc_stack uc_link uc_mcsize uc_mcontext; mcontext_t;
		 struct __darwin_mcontext64: __es __ss __ns; struct __darwin_arm_thread_state64: __x __fp __lr __sp __pc __cpsr;
		 struct __darwin_arm_neon_state64: __v __fpsr __fpcr; union sigval: sival_int sival_ptr; posix_spawnattr_t; posix_spawn_file_actions_t;
		 Dl_info: dli_fname dli_fbase dli_sname dli_saddr; struct clockinfo: hz tick profhz`,
		`PTHREAD_CREATE_JOINABLE PTHREAD_CREATE_DETACHED PTHREAD_MUTEX_NORMAL PTHREAD_MUTEX_ERRORCHECK PTHREAD_MUTEX_RECURSIVE PTHREAD_MUTEX_DEFAULT
		 PTHREAD_PROCESS_SHARED PTHREAD_PROCESS_PRIVATE PTHREAD_SCOPE_SYSTEM PTHREAD_CANCEL_ENABLE PTHREAD_CANCEL_DEFERRED PTHREAD_STACK_MIN PTHREAD_KEYS_MAX
		 _PTHREAD_MUTEX_SIG_init _PTHREAD_COND_SIG_init _PTHREAD_ONCE_SIG_init _PTHREAD_RWLOCK_SIG_init __PTHREAD_SIZE__ __PTHREAD_ATTR_SIZE__
		 __PTHREAD_MUTEX_SIZE__ __PTHREAD_COND_SIZE__ __PTHREAD_RWLOCK_SIZE__ SCHED_OTHER SCHED_FIFO SCHED_RR SEM_VALUE_MAX SI_USER SEGV_MAPERR SEGV_ACCERR
		 BUS_ADRALN FPE_INTDIV ILL_ILLOPC SS_ONSTACK SS_DISABLE SA_NOCLDSTOP SA_NODEFER SA_RESETHAND POSIX_SPAWN_SETSIGMASK POSIX_SPAWN_SETPGROUP
		 POSIX_SPAWN_CLOEXEC_DEFAULT RTLD_LAZY RTLD_NOW RTLD_LOCAL RTLD_GLOBAL CTL_KERN CTL_HW KERN_OSTYPE KERN_OSRELEASE KERN_PROC KERN_ARGMAX HW_NCPU
		 HW_MEMSIZE HW_PAGESIZE CTL_MAXNAME`},
	// What is Apple's alone: the kernel's own headers, where #pragma pack
	// is, and those that say which system a program is for.
	{"apple", "mach/mach.h mach/mach_time.h mach-o/loader.h mach-o/nlist.h mach-o/dyld.h TargetConditionals.h Availability.h AvailabilityMacros.h libkern/OSByteOrder.h sys/attr.h copyfile.h",
		`mach_port_t; kern_return_t; vm_address_t; vm_size_t; mach_vm_address_t; natural_t; mach_msg_header_t: msgh_bits msgh_size msgh_remote_port msgh_local_port msgh_voucher_port msgh_id;
		 mach_msg_body_t; mach_msg_port_descriptor_t; mach_msg_ool_descriptor_t: address size; mach_msg_trailer_t; mach_msg_audit_trailer_t;
		 struct mach_timebase_info: numer denom; struct task_basic_info: suspend_count virtual_size resident_size user_time system_time policy;
		 struct mach_task_basic_info: virtual_size resident_size resident_size_max user_time policy suspend_count;
		 struct vm_region_basic_info_64: protection max_protection inheritance shared reserved offset behavior user_wired_count;
		 struct thread_basic_info: user_time cpu_usage run_state sleep_time; struct host_basic_info: max_cpus memory_size cpu_type max_mem;
		 struct vm_statistics64: free_count active_count faults swapins total_uncompressed_pages_in_compressor;
		 struct mach_header_64: magic cputype cpusubtype filetype ncmds sizeofcmds flags reserved;
		 struct segment_command_64: cmd cmdsize segname vmaddr vmsize fileoff filesize maxprot initprot nsects flags;
		 struct section_64: sectname segname addr size offset align reloff nreloc flags reserved3; struct symtab_command: symoff nsyms stroff strsize;
		 struct dysymtab_command: ilocalsym nundefsym indirectsymoff nlocrel; struct build_version_command: platform minos sdk ntools;
		 struct linkedit_data_command: dataoff datasize; struct nlist_64: n_un n_type n_sect n_desc n_value; struct attrlist: bitmapcount commonattr forkattr;
		 attribute_set_t: commonattr forkattr; struct attrreference: attr_dataoffset attr_length; copyfile_state_t`,
		`KERN_SUCCESS KERN_INVALID_ARGUMENT KERN_FAILURE MACH_PORT_NULL MACH_MSG_SUCCESS MACH_SEND_MSG MACH_RCV_MSG MACH_MSG_TIMEOUT_NONE MACH_MSG_TYPE_COPY_SEND
		 MACH_MSGH_BITS_COMPLEX MACH_PORT_RIGHT_RECEIVE VM_PROT_READ VM_PROT_WRITE VM_PROT_EXECUTE VM_PROT_ALL VM_FLAGS_ANYWHERE VM_INHERIT_COPY
		 TASK_BASIC_INFO MACH_TASK_BASIC_INFO TASK_BASIC_INFO_COUNT MACH_TASK_BASIC_INFO_COUNT THREAD_BASIC_INFO THREAD_BASIC_INFO_COUNT HOST_BASIC_INFO
		 HOST_BASIC_INFO_COUNT HOST_VM_INFO64 HOST_VM_INFO64_COUNT VM_REGION_BASIC_INFO_64 VM_REGION_BASIC_INFO_COUNT_64 ARM_THREAD_STATE64
		 ARM_THREAD_STATE64_COUNT ARM_NEON_STATE64_COUNT MACHINE_THREAD_STATE MACHINE_THREAD_STATE_COUNT CPU_TYPE_ARM64 CPU_SUBTYPE_ARM64_ALL CPU_SUBTYPE_ARM64E
		 CPU_ARCH_ABI64 PAGE_SIZE PAGE_MAX_SIZE MH_MAGIC_64 MH_OBJECT MH_EXECUTE MH_DYLIB MH_PIE MH_TWOLEVEL LC_SEGMENT_64 LC_SYMTAB LC_DYSYMTAB LC_BUILD_VERSION
		 LC_MAIN LC_DYLD_CHAINED_FIXUPS LC_REQ_DYLD PLATFORM_MACOS S_ZEROFILL S_CSTRING_LITERALS S_ATTR_PURE_INSTRUCTIONS N_EXT N_SECT N_UNDF N_PEXT
		 TARGET_OS_MAC TARGET_OS_OSX TARGET_OS_IPHONE TARGET_OS_IOS TARGET_OS_SIMULATOR TARGET_OS_MACCATALYST TARGET_OS_WIN32 TARGET_OS_UNIX TARGET_CPU_ARM64
		 TARGET_CPU_X86_64 TARGET_CPU_ARM TARGET_RT_LITTLE_ENDIAN TARGET_RT_BIG_ENDIAN TARGET_RT_64_BIT TARGET_RT_MAC_MACHO __MAC_OS_X_VERSION_MIN_REQUIRED
		 __MAC_OS_X_VERSION_MAX_ALLOWED MAC_OS_X_VERSION_MIN_REQUIRED MAC_OS_X_VERSION_MAX_ALLOWED __MAC_13_0 __MAC_10_15 MAC_OS_X_VERSION_10_15
		 __API_TO_BE_DEPRECATED ATTR_BIT_MAP_COUNT ATTR_CMN_NAME ATTR_CMN_OBJTYPE ATTR_FILE_TOTALSIZE COPYFILE_ACL COPYFILE_STAT COPYFILE_DATA COPYFILE_ALL
		 COPYFILE_CLONE`},
}

// program is the C of one group: a line for each type, member and constant.
// A macro that the headers do not define prints that, so that the list of
// them above can be wrong in a name without stopping the others.
func (l macLayout) program() string {
	var b strings.Builder
	for _, h := range strings.Fields(l.headers) {
		fmt.Fprintf(&b, "#include <%s>\n", h)
	}
	b.WriteString("#include <stdio.h>\n#include <stddef.h>\nint main(void) {\n")
	for _, ty := range strings.Split(l.types, ";") {
		name, members, _ := strings.Cut(strings.TrimSpace(ty), ":")
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		fmt.Fprintf(&b, "\tprintf(\"%s: size %%lu, align %%lu\\n\", (unsigned long)sizeof(%s), (unsigned long)_Alignof(%s));\n", name, name, name)
		for _, m := range strings.Fields(members) {
			fmt.Fprintf(&b, "\tprintf(\"%s.%s: at %%lu, size %%lu\\n\", (unsigned long)offsetof(%s, %s), (unsigned long)sizeof(((%s *)0)->%s));\n",
				name, m, name, m, name, m)
		}
	}
	for _, c := range strings.Fields(l.consts) {
		fmt.Fprintf(&b, "#ifdef %s\n\tprintf(\"%s = %%lld, size %%lu\\n\", (long long)(%s), (unsigned long)sizeof(%s));\n#else\n\tputs(\"%s is not defined\");\n#endif\n",
			c, c, c, c, c)
	}
	b.WriteString("\treturn 0;\n}\n")
	return b.String()
}

// TestMacOSSDKLayout: for the headers of the SDK that programs use most, the
// types are of the size that clang gives them, their members are where clang
// puts them, and the constants are clang's.
func TestMacOSSDKLayout(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	for _, l := range macLayouts {
		t.Run(l.name, func(t *testing.T) {
			src := filepath.Join(dir, l.name+".c")
			if err := os.WriteFile(src, []byte(l.program()), 0o644); err != nil {
				t.Fatal(err)
			}
			want := runOnMac(t, []string{src}, []abiCC{abiClangMachO("-O0")})
			lines := strings.Count(want, "\n")
			// The list is of what the SDK has: a name that it has not is a
			// mistake of the list, and would compare nothing.
			var missing []string
			for _, line := range strings.Split(want, "\n") {
				if name, ok := strings.CutSuffix(line, " is not defined"); ok {
					missing = append(missing, name)
				}
			}
			if len(missing) > 0 {
				t.Errorf("the SDK does not define: %s", strings.Join(missing, " "))
			}
			got := runOnMac(t, []string{src}, []abiCC{abiGastonMachO(t)})
			if got == want {
				t.Logf("%d lines, as clang prints them", lines)
				return
			}
			gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
			differ := 0
			for i, w := range wantLines {
				g := "(nothing)"
				if i < len(gotLines) {
					g = gotLines[i]
				}
				if g != w {
					if differ++; differ <= 40 {
						t.Errorf("gaston: %s\n clang: %s", g, w)
					}
				}
			}
			t.Errorf("%d of %d lines are not what clang prints", differ, lines)
		})
	}
}

// TestMacOSSDKLayoutPrograms: the programs of TestMacOSSDKLayout are C on
// any host. Where there is no Mac one of them, with types and constants of
// the test's own, compiles for Linux and for macOS without a message, and the
// constant that is not defined is in the branch that says so.
func TestMacOSSDKLayoutPrograms(t *testing.T) {
	l := macLayout{"own", "stdint.h limits.h", "int64_t; struct pair: a b; va_list", "CHAR_BIT NOT_THERE INT64_MAX"}
	text := l.program()
	for _, want := range []string{
		`printf("struct pair.b: at %lu, size %lu\n", (unsigned long)offsetof(struct pair, b), (unsigned long)sizeof(((struct pair *)0)->b));`,
		"#ifdef NOT_THERE\n", "#else\n\tputs(\"NOT_THERE is not defined\");\n#endif\n",
		`printf("va_list: size %lu, align %lu\n", (unsigned long)sizeof(va_list), (unsigned long)_Alignof(va_list));`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the program has no %q:\n%s", want, text)
		}
	}
	src := "struct pair { char a; long b; };\n#include <stdarg.h>\n" +
		"int printf(const char *, ...);\nint puts(const char *);\n" +
		strings.ReplaceAll(text, "#include <stdio.h>\n", "")
	dir := tree(t, map[string]string{"own.c": src})
	bin := driverBin(t)
	for _, target := range [][]string{nil, {macTarget}} {
		args := append(append([]string{}, target...), "-Wall", "-c", "own.c", "-o", "own.o")
		if r := runIn(t, dir, bin, args...); r.status != 0 || r.stderr != "" {
			t.Errorf("gaston %s: status %d\n%s", strings.Join(args, " "), r.status, r.stderr)
		}
	}
}
