/* Two libraries, a plug-in and the program that uses them (GAST-156):

     libdyninner   dyn_inner.c
     libdynouter   dyn_outer.c, which uses libdyninner and exports what
                   dyn_outer.exp lists
     the plug-in   dyn_plugin.c, which the program loads when it runs and
                   which calls back into the program
     the program   dyn_main.c, which prints dyn.want

   No header of a system is included, so that clang compiles them on Linux
   too. */
int printf(const char *, ...);
void *dlopen(const char *, int);
void *dlsym(void *, const char *);
int dlclose(void *);
char *dlerror(void);
int pthread_create(void **, const void *, void *(*)(void *), void *);
int pthread_join(void *, void **);

/* libdyninner */
extern int inner_count;        /* how many times the library was set up */
extern __thread int inner_tls; /* begins at 40 in every thread */
int inner_add(int a, int b);
int inner_bump(void);          /* adds 2 to inner_tls of the thread that calls, and returns it */
int *inner_tls_address(void);  /* where the library has inner_tls for that thread */
void inner_note(char c);       /* each constructor notes a letter */
const char *inner_order(void); /* the letters, in the order in which they came */

/* libdynouter */
struct outer_pair { long a; double b; };
extern long outer_table[4];
extern int (*outer_pointer)(int, int); /* inner_add: an address of another library, in data */
int outer_twice(int x);
int outer_sum(void);                   /* of what the library keeps to itself */
int outer_tls_of_inner(void);          /* inner_tls, as this library reads it */
struct outer_pair outer_make(long a, double b);

/* the plug-in */
int plugin_run(int x);
int *plugin_address(void);             /* where the plug-in has host_value */

/* the program */
extern int host_value;
int host_callback(int x);
