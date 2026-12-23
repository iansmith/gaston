int f(int a, int b)
{
	switch (a) { case 1: case 2: case 1: return 1; }
	switch (a) { case b: return 2; }
	switch (a) { default: default: return 3; }
	return 0;
}
