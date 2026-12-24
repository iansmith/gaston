/* Unions with __attribute__((transparent_union)): an argument is passed as
   the first member of the union is. */
struct pair { long a, b; };
struct ff { float x, y; };
struct s3 { int a[3]; };
struct big { long a[3]; };
struct bigger { long a[5]; };
struct bytes3 { char c[3]; };

typedef union { int *i; char *c; const void *v; } ptr __attribute__((transparent_union));
typedef union { long l; int i; char c; } num __attribute__((transparent_union));
/* in x registers from an even one if it went by the union's own alignment */
typedef union { struct pair p; __int128 i; } wide __attribute__((transparent_union));
/* the first member is an aggregate of floats, the union is not */
typedef union { struct ff f; long l; } mixed __attribute__((transparent_union));
/* the first member goes by value, the union by reference */
typedef union { struct s3 s; struct bigger b; } cut __attribute__((transparent_union));
typedef union { struct big s; struct bigger b; } ref __attribute__((transparent_union));
union __attribute__((aligned(128), transparent_union)) al { struct bytes3 s; };

long f_ptr(int n, ptr p, ptr q);
long f_num(num a, num b, num c);
long f_wide(int n, wide w, int m);
long f_mixed(float a, mixed m, long b, float c);
long f_cut(int n, cut c, int m);
long f_ref(int n, ref r, int m);
long f_al(int n, union al u, int m);
long f_stack(long a, long b, long c, long d, long e, long f, long g, wide w, num n, ptr p, mixed m, int z);
long f_fstack(double a, double b, double c, double d, double e, double f, double g, mixed m, mixed k, float z);
num r_num(num a);
long f_old();
long f_va(int n, ...);
long f_plain(int *p, long n);
