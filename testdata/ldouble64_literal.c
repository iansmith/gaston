/* Under -mlong-double-64 a constant with the suffix L has the type long double
   of that mode, which is 8 bytes; it used to keep the 16 of the default one. */
typedef char size_of_literal[sizeof(1.0L) == sizeof(long double) ? 1 : -1];
typedef char size_is_8[sizeof(1.0L) == 8 ? 1 : -1];
typedef char align_of_literal[_Alignof(__typeof__(1.0L)) == 8 ? 1 : -1];
typedef char type_of_literal[_Generic(1.0L, long double: 1, double: -1, default: -1)];
typedef char type_of_sum[_Generic(1.0L + 1.0, long double: 1, double: -1, default: -1)];
typedef char type_of_hex[_Generic(0x1p0L, long double: 1, default: -1)];

long double one = 1.0L;
__typeof__(2.5L) v = 2.5L;
typedef char size_of_object[sizeof v == 8 ? 1 : -1];

int main(void)
{
	return !(one == 1.0 && v == 2.5 && sizeof(v + 1.0L) == 8);
}
