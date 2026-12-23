/* Runs one JavaScript file with QuickJS: the part of qjs.c that is needed for
 * that, without the interactive prompt, whose source the build of QuickJS
 * generates with a compiler it builds first. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "quickjs-libc.h"

int main(int argc, char **argv)
{
	JSRuntime *rt = JS_NewRuntime();
	JSContext *ctx;
	size_t len;
	uint8_t *buf;
	int flags, status = 0;
	JSValue val;

	if (argc < 2)
		return 2;
	js_std_init_handlers(rt);
	ctx = JS_NewContext(rt);
	JS_AddIntrinsicBigFloat(ctx);
	JS_AddIntrinsicBigDecimal(ctx);
	JS_AddIntrinsicOperators(ctx);
	JS_EnableBignumExt(ctx, 1);
	JS_SetModuleLoaderFunc(rt, NULL, js_module_loader, NULL);
	js_std_add_helpers(ctx, argc - 1, argv + 1);
	js_init_module_std(ctx, "std");
	js_init_module_os(ctx, "os");

	buf = js_load_file(ctx, &len, argv[1]);
	if (!buf) {
		perror(argv[1]);
		return 1;
	}
	flags = JS_DetectModule((const char *)buf, len) ? JS_EVAL_TYPE_MODULE : JS_EVAL_TYPE_GLOBAL;
	val = JS_Eval(ctx, (const char *)buf, len, argv[1], flags);
	if (JS_IsException(val)) {
		js_std_dump_error(ctx);
		status = 1;
	}
	JS_FreeValue(ctx, val);
	js_free(ctx, buf);
	js_std_loop(ctx);
	js_std_free_handlers(rt);
	JS_FreeContext(ctx);
	JS_FreeRuntime(rt);
	printf("status %d\n", status);
	return status;
}
