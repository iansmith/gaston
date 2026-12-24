/* The other file of jit.c. The test also compiles it with gcc and links the
   object with gaston's: gcc's call of __clear_cache gets the linker's
   routine. */
void flush(void *begin, void *end)
{
	__builtin___clear_cache(begin, end);
}
