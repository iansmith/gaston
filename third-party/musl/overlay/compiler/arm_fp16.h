/* <arm_fp16.h> of gaston: the types of the half-precision intrinsics.
   The types with two underscores are the compiler's, and the functions are
   known to it after the declaration of __gaston_arm_neon: see neon.go. */
#ifndef _AARCH64_FP16_H_
#define _AARCH64_FP16_H_

#include <stdint.h>

#ifndef __gaston_arm_scalars
#define __gaston_arm_scalars
typedef __fp16 float16_t;
typedef __bf16 bfloat16_t;
typedef float float32_t;
typedef double float64_t;
#endif

typedef int __gaston_arm_neon;

#endif
