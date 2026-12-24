/* A driver for the single-header stb libraries: stb_image on the files given
   as arguments, stb_image_write on what it decoded, and stb_perlin,
   stb_rect_pack, stb_ds, stb_c_lexer, stb_divide, stb_dxt and stb_hexwave on
   data made here. Everything printed is an integer or a checksum of bytes;
   the floats are checksummed by their bits. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <math.h>

#define STB_IMAGE_IMPLEMENTATION
#include "stb_image.h"
#define STB_IMAGE_WRITE_IMPLEMENTATION
#include "stb_image_write.h"
#define STB_PERLIN_IMPLEMENTATION
#include "stb_perlin.h"
#define STB_RECT_PACK_IMPLEMENTATION
#include "stb_rect_pack.h"
#define STB_DS_IMPLEMENTATION
#include "stb_ds.h"
#define STB_C_LEXER_IMPLEMENTATION
#include "stb_c_lexer.h"
#define STB_DIVIDE_IMPLEMENTATION
#include "stb_divide.h"
#define STB_DXT_IMPLEMENTATION
#include "stb_dxt.h"
#define STB_HEXWAVE_IMPLEMENTATION
#include "stb_hexwave.h"

static unsigned long long fnv(const void *data, size_t n, unsigned long long h)
{
	const unsigned char *p = data;
	while (n--) {
		h ^= *p++;
		h *= 0x100000001b3ULL;
	}
	return h;
}
#define FNV0 0xcbf29ce484222325ULL

static unsigned rnd_state = 12345;
static unsigned rnd(void)
{
	rnd_state = rnd_state * 1103515245u + 12345u;
	return rnd_state >> 8;
}

static void images(int argc, char **argv)
{
	int i, n = 0;

	for (i = 1; i < argc; i++) {
		int w, h, c, w2, h2, c2;
		char name[64];
		unsigned char *px = stbi_load(argv[i], &w, &h, &c, 0);
		unsigned short *px16;
		float *pxf;

		if (!px) {
			printf("%s: %s\n", argv[i], stbi_failure_reason());
			continue;
		}
		printf("%s: %dx%d %d %016llx", argv[i], w, h, c, fnv(px, (size_t)w * h * c, FNV0));
		px16 = stbi_load_16(argv[i], &w2, &h2, &c2, 4);
		printf(" %016llx", fnv(px16, (size_t)w2 * h2 * 8, FNV0));
		stbi_image_free(px16);
		pxf = stbi_loadf(argv[i], &w2, &h2, &c2, 3);
		printf(" %016llx\n", fnv(pxf, (size_t)w2 * h2 * 3 * sizeof(float), FNV0));
		if (n < 6) {
			snprintf(name, sizeof name, "out%d.png", n); stbi_write_png(name, w, h, c, px, w * c);
			snprintf(name, sizeof name, "out%d.bmp", n); stbi_write_bmp(name, w, h, c, px);
			snprintf(name, sizeof name, "out%d.tga", n); stbi_write_tga(name, w, h, c, px);
			snprintf(name, sizeof name, "out%d.jpg", n); stbi_write_jpg(name, w, h, c, px, 60 + 7 * n);
			snprintf(name, sizeof name, "out%d.hdr", n); stbi_write_hdr(name, w2, h2, 3, pxf);
			n++;
		}
		stbi_image_free(pxf);
		stbi_image_free(px);
	}
}

static void perlin(void)
{
	unsigned long long h = FNV0;
	int x, y;

	for (y = 0; y < 64; y++)
		for (x = 0; x < 64; x++) {
			float v[5], d[3];
			v[0] = stb_perlin_noise3_seed(x * 0.13f, y * 0.17f, 0.5f, 0, 0, 0, 7);
			v[1] = stb_perlin_ridge_noise3(x * 0.05f, y * 0.07f, 1.5f, 2.0f, 0.5f, 1.0f, 5);
			v[2] = stb_perlin_fbm_noise3(x * 0.03f, y * 0.11f, 2.5f, 2.0f, 0.5f, 6);
			v[3] = stb_perlin_turbulence_noise3(x * 0.09f, y * 0.02f, 3.5f, 2.0f, 0.5f, 4);
			v[4] = stb_perlin_noise3_derivatives(x * 0.21f, y * 0.19f, 0.25f, 16, 16, 16, 3, &d[0], &d[1], &d[2]);
			h = fnv(v, sizeof v, h);
			h = fnv(d, sizeof d, h);
		}
	printf("perlin %016llx\n", h);
}

static void rects(void)
{
	enum { N = 200 };
	static stbrp_rect r[N];
	static stbrp_node nodes[256];
	stbrp_context ctx;
	int i, heuristic, packed;

	for (heuristic = 0; heuristic < 2; heuristic++) {
		unsigned long long h = FNV0;
		for (i = 0; i < N; i++) {
			r[i].id = i;
			r[i].w = 3 + rnd() % 24;
			r[i].h = 3 + rnd() % 24;
		}
		stbrp_init_target(&ctx, 256, 256, nodes, 256);
		stbrp_setup_heuristic(&ctx, heuristic);
		packed = stbrp_pack_rects(&ctx, r, N);
		for (i = 0; i < N; i++) {
			int v[4] = { r[i].id, r[i].x, r[i].y, r[i].was_packed };
			h = fnv(v, sizeof v, h);
		}
		printf("rects %d: all %d %016llx\n", heuristic, packed, h);
	}
}

struct kv { int key; double value; };
struct skv { char *key; int value; };

static void ds(void)
{
	int *arr = NULL;
	struct kv *map = NULL;
	struct skv *smap = NULL;
	long long sum = 0;
	char name[32];
	int i, k;

	/* The macros of stb_ds evaluate their arguments more than once, so
	   every random number goes through k. */
	for (i = 0; i < 5000; i++) {
		k = rnd() % 100000;
		arrput(arr, k);
	}
	for (i = 0; i < 1000; i++) {
		k = rnd() % arrlen(arr);
		arrdel(arr, k);
	}
	arrins(arr, 10, -7);
	for (i = 0; i < arrlen(arr); i++)
		sum = sum * 31 + arr[i];
	printf("ds array %d %lld %d\n", (int)arrlen(arr), sum, arrpop(arr));

	for (i = 0; i < 20000; i++) {
		k = rnd() % 30000;
		hmput(map, k, i * 0.5);
	}
	for (i = 0; i < 5000; i++) {
		k = rnd() % 30000;
		(void)hmdel(map, k);
	}
	sum = 0;
	for (i = 0; i < 30000; i++)
		if (hmgeti(map, i) >= 0)
			sum += i + (long long)(hmget(map, i) * 2);
	printf("ds map %d %lld\n", (int)hmlen(map), sum);

	sh_new_arena(smap);
	for (i = 0; i < 3000; i++) {
		snprintf(name, sizeof name, "key-%u", rnd() % 2000);
		shput(smap, name, i);
	}
	sum = 0;
	for (i = 0; i < shlen(smap); i++)
		sum = sum * 131 + smap[i].value + (long long)strlen(smap[i].key);
	printf("ds strings %d %lld %d %d\n", (int)shlen(smap), sum, shget(smap, "key-17"), (int)shgeti(smap, "no such key"));
	arrfree(arr);
	hmfree(map);
	shfree(smap);
}

static void lexer(const char *file)
{
	static char store[1 << 16];
	stb_lexer lex;
	unsigned long long h = FNV0;
	long ids = 0, ints = 0, strings = 0, others = 0, size;
	double reals = 0;
	char *text;
	FILE *f = fopen(file, "rb");

	if (!f) {
		printf("lexer: cannot open %s\n", file);
		return;
	}
	fseek(f, 0, SEEK_END);
	size = ftell(f);
	rewind(f);
	text = malloc(size + 1);
	size = fread(text, 1, size, f);
	fclose(f);
	stb_c_lexer_init(&lex, text, text + size, store, sizeof store);
	while (stb_c_lexer_get_token(&lex)) {
		if (lex.token == CLEX_parse_error) {
			printf("lexer: parse error\n");
			break;
		}
		h = fnv(&lex.token, sizeof lex.token, h);
		switch (lex.token) {
		case CLEX_id: ids++; h = fnv(lex.string, strlen(lex.string), h); break;
		case CLEX_intlit: ints += lex.int_number; break;
		case CLEX_floatlit: reals += lex.real_number; break;
		case CLEX_dqstring: strings += lex.string_len; break;
		default: others++;
		}
	}
	printf("lexer %ld %ld %ld %ld %.17g %016llx\n", ids, ints, strings, others, reals, h);
	free(text);
}

static void divide(void)
{
	long long sum = 0;
	int a, b;

	for (a = -300; a <= 300; a += 7)
		for (b = -13; b <= 13; b++) {
			if (b == 0)
				continue;
			sum = sum * 3 + stb_div_trunc(a, b) + 2 * stb_div_floor(a, b) + 3 * stb_div_eucl(a, b)
				+ 5 * stb_mod_trunc(a, b) + 7 * stb_mod_floor(a, b) + 11 * stb_mod_eucl(a, b);
		}
	printf("divide %lld %d %d\n", sum, stb_div_floor(-2147483647 - 1, 3), stb_mod_eucl(-2147483647 - 1, -7));
}

static void dxt(void)
{
	unsigned char block[64], out[16];
	unsigned long long h = FNV0;
	int i, k;

	for (k = 0; k < 400; k++) {
		for (i = 0; i < 64; i++)
			block[i] = (unsigned char)(k < 200 ? rnd() : (i * 4 + k) ^ (rnd() & 15));
		stb_compress_dxt_block(out, block, k & 1, k & 2 ? STB_DXT_HIGHQUAL : STB_DXT_NORMAL);
		h = fnv(out, k & 1 ? 16 : 8, h);
		stb_compress_bc4_block(out, block);
		h = fnv(out, 8, h);
	}
	printf("dxt %016llx\n", h);
}

static void hexwave(void)
{
	static float samples[4096];
	HexWave osc;
	unsigned long long h = FNV0;
	int i;

	hexwave_init(32, 16, NULL);
	hexwave_create(&osc, 1, 0.25f, 0.5f, 0.1f);
	for (i = 0; i < 8; i++) {
		hexwave_generate_samples(samples, 4096, &osc, 0.01f + i * 0.003f);
		if (i == 3)
			hexwave_change(&osc, 0, 0.5f, 0.0f, 0.0f);
		h = fnv(samples, sizeof samples, h);
	}
	hexwave_shutdown(NULL);
	printf("hexwave %016llx\n", h);
}

int main(int argc, char **argv)
{
	images(argc - 1, argv + 1);
	perlin();
	rects();
	ds();
	lexer(argv[1]);
	divide();
	dxt();
	hexwave();
	return 0;
}
