/* Declares narrow() with 64-bit parameters, so that the bits above each
   argument's type are visibly not an extension of it. */
void putl(long v);
long narrow(long a, long b, long c, long d, long e, long f, long g, long h,
            long i, long j, long k, long l, long m, long n);

int main(void)
{
	putl(narrow(0x1234567812345680, 0x1234567812345680, 0x1234567812348000,
	            0x1234567812348000, 0x1234567880000001, 0x1234567880000001, 7, 8,
	            0x1234567812345680, 0x1234567812345680, 0x1234567812348000,
	            0x1234567812348000, 0x1234567880000001, 0x1234567880000001));
	return 0;
}
