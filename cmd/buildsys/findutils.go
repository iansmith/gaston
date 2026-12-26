package main

// findutilsPackage builds GNU find, xargs and locate and runs "make check": the
// tests of gnulib and those of the programs. Its older tests need DejaGnu,
// without which its makefile skips them.
func findutilsPackage() pkg { return gnu("findutils", "findutils-4.10.0") }
