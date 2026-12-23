/* 16-byte scalars. gaston's 16-byte long double holds a double in its low
   half; the gcc side reads that layout through a 16-byte vector, which travels
   exactly as binary128 does. */
#ifdef GASTON
typedef long double wide;
#define MAKE(r, d) (r) = (d)
#define VALUE(w) ((double)(w))
#else
typedef double wide __attribute__((vector_size(16)));
#define MAKE(r, d) (r) = (wide){ (d), 0.0 }
#define VALUE(w) ((w)[0])
#endif
typedef __int128 i128;
wide wides(int a, wide b, double c, wide d, wide e, wide f, wide g, wide h, wide i,
           int j, wide k, double l, wide m);
i128 quads(int a, i128 b, int c, i128 d, int e, i128 f, int g, i128 h);
