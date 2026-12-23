/* The call is never made, but the program still needs the definition. */
int not_defined_anywhere(int);

int main(int argc, char **argv)
{
	return argc > 100 ? not_defined_anywhere(argc) : 0;
}
