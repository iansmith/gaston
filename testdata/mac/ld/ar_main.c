/* A program of four files for the tests of archives (macld_test.go): main
   needs one function of each of two members, and the third member is not
   needed by anything. */
int from_first(int);
int a_member_with_a_name_longer_than_any_header_takes(int);
int main(void) { return from_first(1) + a_member_with_a_name_longer_than_any_header_takes(2) == 36 ? 0 : 1; }
