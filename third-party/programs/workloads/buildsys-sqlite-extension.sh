# The extension step of the sqlite-shared package of cmd/buildsys: a library
# with a function for SQL, which the sqlite3 program loads. $1 is the compiler.
# For macOS, where the library is a plug-in, $2 has the options that make one
# and $3 its name.
cat >answer.c <<'C'
#include "sqlite3ext.h"
SQLITE_EXTENSION_INIT1
static __thread int answer = 41;
static void f(sqlite3_context *c, int n, sqlite3_value **v)
{
	sqlite3_result_int(c, ++answer);
}
int sqlite3_answer_init(sqlite3 *db, char **err, const sqlite3_api_routines *api)
{
	SQLITE_EXTENSION_INIT2(api);
	return sqlite3_create_function(db, "answer", 0, SQLITE_UTF8, 0, f, 0, 0);
}
C
$1 ${2:--shared -fPIC} -o "${3:-answer.so}" answer.c && printf '.load ./answer\nselect answer(), '\''loaded'\'';\n' | ./sqlite3
