/* Cancellation of a thread that is blocked in a system call. The handler has
 * to recognise the interrupted instruction from the signal frame, once with
 * cancellation enabled (read) and once masked (pthread_cond_wait). */
#include <pthread.h>
#include <stdio.h>
#include <unistd.h>

static pthread_mutex_t mx = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t cv = PTHREAD_COND_INITIALIZER;
static int fd[2], ready;

static void cleanup(void *what)
{
	printf("cleanup %s\n", (char *)what);
	if (*(char *)what == 'c') pthread_mutex_unlock(&mx);
}

static void *reader(void *arg)
{
	char c;
	pthread_cleanup_push(cleanup, "read");
	read(fd[0], &c, 1);
	pthread_cleanup_pop(0);
	return 0;
}

static void *waiter(void *arg)
{
	pthread_mutex_lock(&mx);
	ready = 1;
	pthread_cleanup_push(cleanup, "cond");
	while (ready) pthread_cond_wait(&cv, &mx);
	pthread_cleanup_pop(0);
	pthread_mutex_unlock(&mx);
	return 0;
}

int main(void)
{
	pthread_t t;
	void *ret;

	alarm(10); /* a request that is lost must not hang the test */
	if (pipe(fd)) return 1;
	pthread_create(&t, 0, reader, 0);
	usleep(20000);
	pthread_cancel(t);
	pthread_join(t, &ret);
	printf("read: %s\n", ret == PTHREAD_CANCELED ? "canceled" : "returned");

	pthread_create(&t, 0, waiter, 0);
	usleep(20000);
	pthread_mutex_lock(&mx);
	pthread_cancel(t);
	pthread_mutex_unlock(&mx);
	usleep(50000);
	/* a waiter that ignored the request leaves its loop here */
	pthread_mutex_lock(&mx);
	ready = 0;
	pthread_cond_broadcast(&cv);
	pthread_mutex_unlock(&mx);
	pthread_join(t, &ret);
	printf("cond: %s\n", ret == PTHREAD_CANCELED ? "canceled" : "returned");
	return 0;
}
