/* For the xxhash-no-xxh3 entry: XXH32 and XXH64 of files, at once and in
 * pieces.  xxhsum itself cannot be built without XXH3. */
#include <stdio.h>
#include "xxhash.h"

int main(int argc, char **argv) {
    static unsigned char buf[2 << 20];
    for (int i = 1; i < argc; i++) {
        FILE *f = fopen(argv[i], "rb");
        if (!f) {
            perror(argv[i]);
            return 1;
        }
        size_t n = fread(buf, 1, sizeof buf, f);
        fclose(f);
        printf("%s %zu %08x %016llx\n", argv[i], n, XXH32(buf, n, 0),
               (unsigned long long)XXH64(buf, n, 0));
        XXH32_state_t *s32 = XXH32_createState();
        XXH64_state_t *s64 = XXH64_createState();
        XXH32_reset(s32, 1);
        XXH64_reset(s64, 1);
        for (size_t at = 0, step = 1; at < n; at += step, step = step % 97 + 1) {
            size_t len = step < n - at ? step : n - at;
            XXH32_update(s32, buf + at, len);
            XXH64_update(s64, buf + at, len);
        }
        printf("%s streamed %08x %016llx\n", argv[i], XXH32_digest(s32),
               (unsigned long long)XXH64_digest(s64));
        XXH32_freeState(s32);
        XXH64_freeState(s64);
    }
    return 0;
}
