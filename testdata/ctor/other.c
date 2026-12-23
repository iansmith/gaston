int printf(const char *, ...);
void elsewhere(void) { printf("elsewhere, not a constructor in this file\n"); }
__attribute__((constructor(150), section(".text.startup"))) void first(void) { printf("other 150\n"); }
__attribute__((weak, constructor)) void second(void) { printf("other plain\n"); }
__attribute__((destructor)) static void last(void) { printf("other bye\n"); }
