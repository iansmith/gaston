/* gaston does not parse a named "unsigned short" parameter yet. */
typedef unsigned short u16;

long ints10(int a, int b, int c, int d, int e, int f, int g, int h, int i, int j);
long widths(signed char a, unsigned char b, short c, u16 d,
            int e, unsigned int f, long g, unsigned long h,
            signed char i, unsigned char j, short k, u16 l,
            int m, unsigned int n, long o, char *p);
double doubles10(double a, double b, double c, double d, double e,
                 double f, double g, double h, double i, double j);
float floats10(float a, float b, float c, float d, float e,
               float f, float g, float h, float i, float j);
double mixed(int a, double b, long c, float d, int e, int f, int g, int h,
             int i, int j, float k, double l, double m, double n, double o,
             double p, float q, int r, double s, unsigned char t);
int fcmp(float a, double b, float c);
float halff(float x);
double halfd(double x);
unsigned long ulong_max(void);
char *second(char *a, char *b);
int apply(int (*fn)(int, int, int, int, int, int, int, int, int, int), int base);
