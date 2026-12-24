package main

import "testing"

// nullptrArgForms are calls of builtins with a nullptr_t among the arguments.
var nullptrArgForms = []struct{ src, want string }{
	{"long f(void) { return __builtin_expect(nullptr, 0); }", "EEEE"},
	{"long f(void) { return __builtin_expect(1, nullptr); }", "EEEE"},
	{"long f(void) { return __builtin_expect_with_probability(nullptr, 0, 0.5); }", "EEEE"},
	{"void f(int *p) { __atomic_store_n(p, nullptr, 0); }", "EEEE"},
	{"void f(int **p) { __atomic_store_n(p, nullptr, 0); }", "..EE"},
	{"void f(int *p) { __atomic_fetch_add(p, nullptr, 0); }", "EEEE"},
	{"void f(int *p) { __atomic_load_n(p, nullptr); }", "EEEE"},
	{"void f(int *p) { __atomic_load_n(nullptr, 0); }", "EEEE"},
	{"void f(int *p) { __atomic_store(p, nullptr, 0); }", "EEEE"},
	{"void f(int *p, int *q) { __atomic_compare_exchange_n(p, q, nullptr, 0, 0, 0); }", "EEEE"},
	{"void f(int *p, int *q) { __atomic_compare_exchange_n(p, q, 1, nullptr, 0, 0); }", "..EE"},
	{"void f(int **p, int **q) { __atomic_compare_exchange_n(p, q, nullptr, 0, 0, 0); }", "..EE"},
	{"void f(int *p) { __sync_fetch_and_add(p, nullptr); }", "EEEE"},
	{"void f(int **p) { __sync_bool_compare_and_swap(p, nullptr, nullptr); }", "..EE"},
	{"void f(int *p) { __sync_bool_compare_and_swap(p, nullptr, 1); }", "EEEE"},
	{"void f(typeof(nullptr) *p) { __atomic_store_n(p, nullptr, 0); }", "EEEE"},
	{"void f(typeof(nullptr) *p) { __atomic_load_n(p, 0); }", "EEEE"},
	{"void f(typeof(nullptr) *p) { __atomic_fetch_add(p, 1, 0); }", "EEEE"},
	{"void f(typeof(nullptr) *p) { __atomic_exchange_n(p, 0, 0); }", "EEEE"},
	{"int f(void) { return __atomic_is_lock_free(4, nullptr); }", "..EE"},
	{"int f(void) { return __atomic_always_lock_free(4, nullptr); }", "..EE"},
	{"void f(int *p) { __atomic_test_and_set(p, nullptr); }", "EEEE"},
	{"void f(int *p) { __atomic_clear(nullptr, 0); }", "..EE"},
	{"void f(void) { __atomic_thread_fence(nullptr); }", "EEEE"},
	{"void f(void) { __builtin_prefetch(nullptr); }", "..EE"},
	{"void f(int *p) { __builtin_prefetch(p, nullptr); }", "..EE"},
	{"unsigned long f(void) { return __builtin_object_size(nullptr, 0); }", "..EE"},
	{"int f(void) { return __builtin_constant_p(nullptr); }", "..EE"},
	{"int f(void) { return __builtin_popcount(nullptr); }", "EEEE"},
	{"void *f(void) { return __builtin_alloca(nullptr); }", "EEEE"},
	{"int f(int x) { return __builtin_add_overflow(x, nullptr, &x); }", "EEEE"},
	{"void *f(void *p) { return __builtin_assume_aligned(p, nullptr); }", "EEEE"},
	{"void *f(void *p) { return __builtin_assume_aligned(nullptr, 8); }", "..EE"},
	{"int f(void) { return __builtin_isnan(nullptr); }", "EEEE"},
	{"void f(_Atomic(int) *p) { *p = nullptr; }", "EEEE"},
	{"void f(int *p) { __atomic_fetch_and(p, nullptr, 0); __atomic_exchange_n(p, nullptr, 0); }", "EEEE"},
	{"int f(void) { return __builtin_classify_type(nullptr); }", "..EE"},
	{"void f(void) { __builtin_memset(nullptr, 0, 0); __builtin_free(nullptr); }", "..EE"},
	{"void f(char *p) { __builtin_memset(p, nullptr, 0); }", "EEEE"},
}

// TestNullptrArguments compiles nullptrArgForms, whose results are those of
// gcc 13.
func TestNullptrArguments(t *testing.T) { checkForms(t, nullptrArgForms) }
