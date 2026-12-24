[[nodiscard]] long l(void); [[nodiscard]] char c(void); [[nodiscard]] unsigned u(void); [[nodiscard]] int *p(void); [[nodiscard]] float f(void); [[nodiscard]] unsigned char uc(void); [[nodiscard]] _Bool b(void);
void t(void){
(long)(void*)l();
(long)(int)l();
(long)(unsigned long)l();
(char)(int)c();
(char)(unsigned char)c();
(char)(signed char)c();
(unsigned)(int)u();
(unsigned)(long)u();
(int*)(void*)p();
(int*)(long)p();
(int*)(char*)p();
(float)(double)f();
(float)(int)f();
(unsigned char)(char)uc();
(_Bool)(int)b();
(_Bool)(char)b();
(long)(long long)l();
(long)(double)l();
(int*)(const int*)p();
(int*)(unsigned long)(void*)p();
}
