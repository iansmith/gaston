// A member whose type is that of a variable length array, by typeof: the size is the one that the array has.
int printf(const char*,...); int g(int x){printf("g%d ",x);return x;}
int main(void){ int n=3; int vla[n]; int m2[g(2)][n]; n=7; struct { char c; __typeof__(vla) m; __typeof__(m2) q; short z; } x, y; x.m[2]=5; x.q[1][2]=6; x.z=9; y=x;
 printf("%d %d %d %d %d %d\n",(int)sizeof x,(int)sizeof x.m,(int)sizeof x.q,y.m[2],y.q[1][2],y.z); struct { __typeof__(int[g(4)]) a; int k; } w; w.k=1; printf("%d %d\n",(int)sizeof w,w.k); return 0; }
