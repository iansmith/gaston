/* References from code and from an initializer. */
extern int used_in_code;
extern int used_in_data;
int *ptr = &used_in_data;

int main(void)
{
	return ptr == &used_in_code;
}
