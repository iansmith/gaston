/* A log line names the file that wrote it without the directories of the
   build: __FILE_NAME__ is gcc's macro for that. __TIMESTAMP__ is the time the
   file was last changed, as asctime writes it. */
#include <stdio.h>
#include <string.h>

#define LOG(msg) printf("%s:%d: %s\n", __FILE_NAME__, __LINE__, msg)

static const char stamp[] = __TIMESTAMP__;

int main(void)
{
	LOG("start");
#line 40 "some/where/else.c"
	LOG("moved");
	printf("%d %c%c %d\n", (int)strlen(stamp), stamp[13], stamp[16], strcmp(__FILE_NAME__, strrchr(__FILE__, '/') + 1));
	return 0;
}
