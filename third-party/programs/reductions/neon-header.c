// gaston: compile-error "NEON intrinsics are not supported"; gcc: "10"
/* gcc prints 10; gaston: "#include <arm_neon.h>: gaston does not have this
   compiler header: NEON intrinsics are not supported". AArch64 always has
   NEON, so a program may include the header on `__aarch64__` alone, without
   asking for `__ARM_NEON` (which gaston does not define). */
#include <stdio.h>
#if defined(__aarch64__)
#include <arm_neon.h>
#endif
int main(void) {
#if defined(__aarch64__)
    uint32x4_t v = vdupq_n_u32(1);
    v = vaddq_u32(v, vsetq_lane_u32(7, v, 2));
    printf("%u\n", vgetq_lane_u32(v, 0) + vgetq_lane_u32(v, 2));
#else
    puts("10");
#endif
    return 0;
}
