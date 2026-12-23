/* open, unlink, errno and the streams over them. The flags and error numbers
 * are the kernel's. rt_posix.want is what gcc prints for this file. */
#include <stdio.h>
#include <errno.h>
#include <string.h>
#include <fcntl.h>
#include <unistd.h>
#include <stdlib.h>
int main(void){
  char b[64]; int fd = open("f.txt", O_WRONLY|O_CREAT|O_TRUNC, 0600);
  printf("%d\n", fd >= 0); printf("%ld\n", (long)write(fd,"abc",3)); close(fd);
  fd = open("f.txt", O_WRONLY|O_APPEND); write(fd,"de",2); close(fd);
  fd = open("f.txt", O_RDONLY); int n = read(fd,b,sizeof b); printf("%d %.*s\n", n, n, b); close(fd);
  printf("%d\n", open("f.txt", O_WRONLY|O_CREAT|O_EXCL, 0600)); printf("%d %s\n", errno==EEXIST, "-");
  printf("%d\n", unlink("f.txt")); printf("%d\n", unlink("f.txt")); printf("%d %s\n", errno==ENOENT, "-");
  static char longn[600]; memset(longn,'x',500);
  printf("%d\n", open(longn, O_RDONLY)); printf("%d %s\n", errno==ENAMETOOLONG, "-");
  printf("%d\n", open(".", O_WRONLY)); printf("%d %s\n", errno==EISDIR, "-");
  errno = ENOENT; perror("p");
  FILE *f = fopen("g.txt","w"); fputs("q\n",f); putc('r',f); fclose(f); f=fopen("g.txt","a"); fputc('s',f); fclose(f);
  f=fopen("g.txt","r"); int c; while((c=getc(f))!=EOF) putchar(c); putchar('\n'); fclose(f);
  printf("%d\n", fopen("/nonexistent/x","r")==0 && errno==ENOENT); remove("g.txt");
  return 0;}
