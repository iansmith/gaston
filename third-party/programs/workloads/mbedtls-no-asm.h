/* The user configuration of the mbedtls-no-asm entry of cmd/progtest, read
   after the package's mbedtls_config.h (MBEDTLS_USER_CONFIG_FILE). It takes
   out the two options of the default configuration that are not C:
   MBEDTLS_HAVE_ASM, inline assembly in the constant-time and multiplication
   code, and MBEDTLS_AESCE_C, AES with the instructions of the processor
   through <arm_neon.h>. Both builds use it, so both run the portable code. */
#undef MBEDTLS_HAVE_ASM
#undef MBEDTLS_AESCE_C
