# The test step of cmd/buildsys's python package, read by sh in the directory
# of the build with make's -j as its argument: a slice of CPython's test suite,
# run by its own runner (python -m test), with one line for each test module in
# the form that cmd/buildsys reads, "CLASS: name". A module that the runner
# does not mention fails. The status is that of the filter: the modules that
# fail are in the baseline.
#
# The slice is chosen by subject and not by result: what is written in C, which
# is what the compiler had to get right. Left out altogether: what needs the
# network, a terminal, Tk, curses or a library that is not here (_ctypes,
# _ssl, _sqlite3, _bz2, _lzma, dbm, readline); the parts of the standard library
# that are Python alone, whose tests run the same interpreter once more (asyncio,
# email, html, http, idlelib, importlib, logging, unittest, urllib, xmlrpc, ...);
# and multiprocessing and concurrent.futures, for the time.

# These take longest and start first, so that none of them is left to run alone.
slow="test_json test_subprocess test_fstring test_socket test_decimal
test_tarfile test_pickle test_zipfile test_weakref test_io"

# Objects/ and Python/ceval.c: the types and the statements.
language="test_abstract_numbers test_asyncgen test_augassign test_baseexception
test_bigmem test_binop test_bool test_buffer test_builtin test_bytes test_call
test_class test_compare test_complex test_contains test_context test_contextlib
test_coroutines test_decorators test_defaultdict test_deque test_descr
test_descrtut test_dict test_dict_version test_dictcomps test_dictviews
test_dynamic test_dynamicclassattribute test_enumerate test_except_star
test_exception_group test_exception_hierarchy test_exception_variations
test_exceptions test_extcall test_finalization test_float test_format
test_funcattrs test_gc test_generators test_genericalias test_genericclass
test_genexps test_global test_grammar test_hash test_index test_int
test_int_literal test_isinstance test_iter test_iterlen test_keywordonlyarg
test_list test_listcomps test_long test_longexp test_memoryview test_metaclass
test_module test_named_expressions test_numeric_tower test_opcodes
test_ordered_dict test_patma test_pep646_syntax test_picklebuffer
test_positional_only_arg test_pow test_property test_raise test_range
test_richcmp test_scope test_set test_setcomps test_slice test_sort test_string
test_string_literals test_strtod test_structseq test_subclassinit test_super
test_traceback test_tuple test_type_aliases test_type_annotations
test_type_cache test_type_comments test_type_params test_typechecks test_types
test_typing test_ucn test_unary test_unicode test_unicode_file
test_unicode_file_functions test_unicode_identifiers test_unpack test_unpack_ex
test_userdict test_userlist test_userstring test_utf8source test_weakset
test_with test_yield_from"

# Parser/ and Python/: the parser, the compiler, the C API and the run time.
compiler="test__opcode test__xxinterpchannels test__xxsubinterpreters test_ast
test_atexit test_audit test_capi test_clinic test_cmd_line test_cmd_line_script
test_code test_codeop test_compile test_compiler_assemble test_compiler_codegen
test_crashers test_dis test_embed test_eof test_faulthandler test_flufl
test_frame test_frozen test_getpath test_import test_interpreters test_keyword
test_marshal test_monitoring test_opcache test_peepholer test_perfmaps
test_repl test_source_encoding test_symtable test_syntax test_sys
test_sys_setprofile test_sys_settrace test_sysconfig test_tokenize test_trace
test_tracemalloc test_unparse test_utf8_mode test_warnings test_xxtestfuzz"

# Modules/: the C modules of the standard library.
modules="test__locale test_abc test_array test_audioop test_base64
test_binascii test_bisect test_charmapcodec test_cmath test_codeccallbacks
test_codecencodings_cn test_codecencodings_hk test_codecencodings_iso2022
test_codecencodings_jp test_codecencodings_kr test_codecencodings_tw
test_codecmaps_cn test_codecmaps_hk test_codecmaps_jp test_codecmaps_kr
test_codecmaps_tw test_codecs test_collections test_copy test_copyreg
test_cprofile test_crypt test_csv test_datetime test_enum test_fractions
test_functools test_gzip test_hashlib test_heapq test_hmac test_itertools
test_locale test_math test_math_property test_minidom test_multibytecodec
test_operator test_pickletools test_pulldom test_pyexpat test_queue test_random
test_re test_sax test_statistics test_strftime test_stringprep test_strptime
test_struct test_time test_unicodedata test_uuid test_xml_etree
test_xml_etree_c test_zipimport test_zlib"

# The same, of the modules that are system calls: files, processes, threads.
system="test_bufio test_c_locale_coercion test_eintr test_epoll test_errno
test_fcntl test_file test_file_eintr test_fileinput test_fileio test_fileutils
test_fork1 test_getpass test_grp test_largefile test_memoryio test_mmap
test_openpty test_os test_pipes test_poll test_popen test_posix test_posixpath
test_print test_pty test_pwd test_resource test_select test_selectors
test_signal test_spwd test_stat test_syslog test_tempfile test_termios
test_thread test_threadedtempfile test_threading test_threading_local
test_threadsignals test_tty test_univnewlines test_wait3 test_wait4"

# CPython lets C code recurse 10,000 deep, which unoptimized code cannot do in
# the usual 8 MiB. A Mac gives a stack 64 MiB at most, which is its hard limit.
case $(uname -s) in
Darwin) ulimit -s "$(ulimit -H -s)" || exit 1 ;;
*) ulimit -s 1048576 || exit 1 ;;
esac

# On a Mac the program is python.exe: the file system there takes "python"
# for the directory Python.
python=./python
test -f python.exe && python=./python.exe

# -i: this test calls fileno() on a FILE that has been closed, which musl has
# given back, and takes the rest of test_capi with it in both builds.
list=$(printf '%s\n' $slow $language $compiler $modules $system)
$python -m test "$1" --timeout 300 -i test_run_fileexflags $list </dev/null 2>&1 |
	awk -v list="$(echo $list)" '
	{ print }
	# "0:00:41 load avg: 30.25 [ 98/275/11] test_x passed (3.1 sec) -- running ..."
	match($0, /^[0-9:]+ load avg: [0-9.]+ \[ *[0-9\/]+\] /) {
		split(substr($0, RLENGTH + 1), word, " ")
		class[word[1]] = "FAIL"
		if (word[2] == "passed") class[word[1]] = "PASS"
		if (word[2] == "skipped" || word[2] == "ran") class[word[1]] = "SKIP"
	}
	END {
		n = split(list, name, " ")
		for (i = 1; i <= n; i++)
			print (name[i] in class ? class[name[i]] : "FAIL") ": " name[i]
		print n " modules"
	}'
