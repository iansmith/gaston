#pragma once
#pragma GCC system_header
/* GNU C that -pedantic would warn of in a header of the program. */
static inline int from_header(int n) { return ({ int twice = 2 * n; twice; }) + (0 ?: n); }
