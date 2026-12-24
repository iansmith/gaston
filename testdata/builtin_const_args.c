/* The library functions called by their __builtin_ names, with no declaration
   in sight, take pointers to const where the library's prototypes do. */
int printf(const char *, ...);
struct s { int a, b; };
static const char greeting[] = "hello, world";
static const struct s proto = { 3, 4 };
int main(void) {
	const char *cs = greeting;
	const void *cv = &proto;
	const unsigned char *cu = (const unsigned char *)greeting;
	char buf[32];
	struct s copy;
	__builtin_memcpy(&copy, cv, sizeof copy);
	__builtin_memmove(buf, cs, 13);
	printf("%d %d %s\n", copy.a, copy.b, buf);
	printf("%d %d %d\n", (int)__builtin_strlen(cs), __builtin_strcmp(cs, greeting), __builtin_strncmp(cs, "help", 3));
	printf("%d %d\n", __builtin_memcmp(cv, &proto, sizeof proto), __builtin_memcmp(cu, cs, 5));
	printf("%s %s %s\n", (char *)__builtin_memchr(cs, 'w', 13), __builtin_strchr(cs, ','), __builtin_strrchr(cs, 'o'));
	printf("%s\n", __builtin_strstr(cs, "wor"));
	__builtin_strcpy(buf, cs);
	__builtin_strcat(buf, cs + 5);
	__builtin_strncat(buf, cs, 2);
	printf("%s\n", buf);
	__builtin_strncpy(buf, cs + 7, 6);
	printf("%s\n", buf);
	__builtin_prefetch(cs);
	__builtin_prefetch(cv, 0, 3);
	const int *ci = __builtin_assume_aligned(&proto.a, 4);
	printf("%d\n", *ci);
	__builtin_puts(cs);
	__builtin_printf(cs + 12);
	__builtin_snprintf(buf, sizeof buf, cs + 7);
	__builtin_sprintf(buf + 5, cs + 5);
	printf("%s\n", buf);
	char *d = __builtin_strdup(cs);
	printf("%s\n", d);
	__builtin_free(d);
	return 0;
}
