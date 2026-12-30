/* A member of the archive of the program of link_main.c: the program needs
   it, and it needs a function of the program. */
int other_add(int, int);
static int member_data[] = { 10, 20, 30 };
int from_archive(int x) { return other_add(x, member_data[1]); }
