/* A program for TestMacOSResolveSDK (macld_test.go), on a Mac: it needs
   functions of four of the libraries that libSystem hands on, one of them
   by a weak reference. */
#include <math.h>
#include <pthread.h>
#include <stdio.h>

extern __int128 __divti3(__int128, __int128);
extern unsigned long strlcat(char *, const char *, unsigned long) __attribute__((weak));

static void *thread(void *p) { return p; }

int main(void) {
	pthread_t t;
	volatile double x = 0.5;
	double s = sin(x);
	char buf[8] = "";
	__int128 q = __divti3((__int128)1 << 70, 3);
	pthread_create(&t, 0, thread, 0);
	pthread_join(t, 0);
	if (strlcat) strlcat(buf, "ok", sizeof buf);
	printf("%s %.3f %d\n", buf, s, (int)(q >> 60));
	return 0;
}
