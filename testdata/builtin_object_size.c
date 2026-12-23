int printf(const char *, ...);
typedef unsigned long size_t;
void *memcpy(void *, const void *, size_t);
static int checked;
static void *copy_chk(void *d, const void *s, size_t n, size_t dn) { checked++; return memcpy(d, s, n); }
/* the way a fortified header uses it */
#define copy(d, s, n) (__builtin_object_size(d, 0) != (size_t)-1 ? copy_chk(d, s, n, __builtin_object_size(d, 0)) : memcpy(d, s, n))
struct s { char a[10]; char b[20]; };
int main(int argc, char **argv) {
	char *p = argv[0]; int i = 0; struct s *sp = (struct s *)argv; void *vp = argv; char **pp = argv;
	printf("%lu %lu %lu %lu\n", __builtin_object_size(p, 0), __builtin_object_size(p, 1), __builtin_object_size(p, 2), __builtin_object_size(p, 3));
	printf("%lu %lu %lu %lu\n", __builtin_object_size(vp, 0), __builtin_object_size(pp[0], 1), __builtin_object_size(sp->b, 2), __builtin_object_size(&sp->b[3], 3));
	printf("%lu", __builtin_object_size(p + i++, 0)); printf(" %d\n", i);
	printf("%d %d\n", (int)sizeof(__builtin_object_size(p, 0)), (__builtin_object_size(p, 2), -1) < 0u ? 0 : 1);
	printf("%lu %lu\n", __builtin_dynamic_object_size(p, 1 - 1), __builtin_dynamic_object_size(p, 1 + 2));
	printf("%d %d\n", __builtin_object_size(p, 0) == (size_t)-1, __builtin_object_size(p, 2) == 0);
	{ char dst[4]; char *d = argc > 100 ? p : dst; copy(d, "abc", 4); printf("%s %d\n", d, checked); }
	return 0;
}
