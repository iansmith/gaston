/* A workload for LibTomCrypt under cmd/progtest: every cipher, hash, MAC,
   authenticated mode, stream cipher and generator of the library on fixed
   input, and the public-key operations with a generator that is seeded with
   fixed bytes, so that keys, signatures and ciphertexts are the same bytes in
   every build. The package's own tests check themselves and print times;
   this prints what was computed. */
#include <tomcrypt.h>
#include <stdio.h>
#include <string.h>

static unsigned char msg[4096], key[128], iv[64], out[8192], back[8192];
static int sha256_idx;

static void put(const char *what, const char *name, const unsigned char *p, unsigned long n)
{
   unsigned long i;
   printf("%s %s %lu:", what, name, n);
   if (n > 40) { /* the digest of a long result, and its start */
      unsigned char md[32];
      unsigned long mdlen = sizeof md;
      hash_memory(sha256_idx, p, n, md, &mdlen);
      for (i = 0; i < 8; i++) printf("%02x", p[i]);
      printf("..");
      p = md, n = mdlen;
   }
   for (i = 0; i < n; i++) printf("%02x", p[i]);
   printf("\n");
}

static int failed(const char *what, const char *name, int err)
{
   if (err != CRYPT_OK) printf("%s %s: %s\n", what, name, error_to_string(err));
   return err != CRYPT_OK;
}

static void hashes(void)
{
   int i;
   for (i = 0; i < TAB_SIZE && hash_descriptor[i].name != NULL; i++) {
      const char *name = hash_descriptor[i].name;
      unsigned long n, lens[] = {0, 3, 55, 64, 119, 1000, 4096};
      unsigned k;
      for (k = 0; k < sizeof lens / sizeof lens[0]; k++) {
         n = sizeof out;
         if (failed("hash", name, hash_memory(i, msg, lens[k], out, &n))) break;
         put("hash", name, out, n);
      }
      n = sizeof out;
      if (!failed("hmac", name, hmac_memory(i, key, 20, msg, 1000, out, &n))) put("hmac", name, out, n);
      n = 40;
      if (!failed("pbkdf2", name, pkcs_5_alg2(msg, 9, key, 8, 37, i, out, &n))) put("pbkdf2", name, out, n);
      if (!failed("hkdf", name, hkdf(i, key, 13, msg, 10, msg + 100, 22, out, 42))) put("hkdf", name, out, 42);
   }
}

static void ciphers(void)
{
   int i;
   for (i = 0; i < TAB_SIZE && cipher_descriptor[i].name != NULL; i++) {
      const char *name = cipher_descriptor[i].name;
      int ks = 64, bl = cipher_descriptor[i].block_length, small;
      unsigned long n;
      symmetric_ECB ecb;
      symmetric_CBC cbc;
      symmetric_CTR ctr;
      symmetric_CFB cfb;
      symmetric_OFB ofb;

      if (failed("keysize", name, cipher_descriptor[i].keysize(&ks))) continue;
      small = cipher_descriptor[i].min_key_length;
      printf("cipher %s: block %d, key %d to %d, uses %d\n", name, bl, small, cipher_descriptor[i].max_key_length, ks);

      if (!failed("ecb", name, ecb_start(i, key, ks, 0, &ecb))) {
         ecb_encrypt(msg, out, 64 * bl, &ecb);
         put("ecb", name, out, 64 * bl);
         ecb_decrypt(out, back, 64 * bl, &ecb);
         printf("ecb %s back: %s\n", name, memcmp(back, msg, 64 * bl) == 0 ? "same" : "DIFFERENT");
         ecb_done(&ecb);
      }
      if (!failed("ecb, smallest key", name, ecb_start(i, key + 7, small, 0, &ecb))) {
         ecb_encrypt(msg, out, bl, &ecb);
         put("ecb, smallest key", name, out, bl);
         ecb_done(&ecb);
      }
      if (!failed("cbc", name, cbc_start(i, iv, key, ks, 0, &cbc))) {
         cbc_encrypt(msg, out, 60 * bl, &cbc);
         put("cbc", name, out, 60 * bl);
         cbc_setiv(iv, bl, &cbc);
         cbc_decrypt(out, back, 60 * bl, &cbc);
         printf("cbc %s back: %s\n", name, memcmp(back, msg, 60 * bl) == 0 ? "same" : "DIFFERENT");
         cbc_done(&cbc);
      }
      if (!failed("ctr", name, ctr_start(i, iv, key, ks, 0, CTR_COUNTER_BIG_ENDIAN | LTC_CTR_RFC3686, &ctr))) {
         ctr_encrypt(msg, out, 333, &ctr);
         ctr_encrypt(msg + 333, out + 333, 668, &ctr);
         put("ctr", name, out, 1001);
         ctr_done(&ctr);
      }
      if (!failed("cfb", name, cfb_start(i, iv, key, ks, 0, &cfb))) {
         cfb_encrypt(msg, out, 1001, &cfb);
         put("cfb", name, out, 1001);
         cfb_done(&cfb);
      }
      if (!failed("ofb", name, ofb_start(i, iv, key, ks, 0, &ofb))) {
         ofb_encrypt(msg, out, 1001, &ofb);
         put("ofb", name, out, 1001);
         ofb_done(&ofb);
      }

      n = sizeof out;
      if (!failed("omac", name, omac_memory(i, key, ks, msg, 1001, out, &n))) put("omac", name, out, n);
      n = sizeof out;
      if (!failed("pmac", name, pmac_memory(i, key, ks, msg, 1001, out, &n))) put("pmac", name, out, n);
      n = sizeof out;
      if (!failed("xcbc", name, xcbc_memory(i, key, ks, msg, 1001, out, &n))) put("xcbc", name, out, n);
      n = sizeof out;
      if (!failed("f9", name, f9_memory(i, key, ks, msg, 1001, out, &n))) put("f9", name, out, n);

      if (bl == 16) {
         unsigned char tag[16];
         symmetric_xts xts;
         n = sizeof tag;
         if (!failed("gcm", name, gcm_memory(i, key, ks, iv, 12, msg + 2000, 77, msg, 1001, out, tag, &n, GCM_ENCRYPT))) {
            put("gcm", name, out, 1001);
            put("gcm tag", name, tag, n);
         }
         n = sizeof tag;
         if (!failed("ccm", name, ccm_memory(i, key, ks, NULL, iv, 13, msg + 2000, 77, msg, 1001, out, tag, &n, CCM_ENCRYPT))) {
            put("ccm", name, out, 1001);
            put("ccm tag", name, tag, n);
         }
         n = sizeof tag;
         if (!failed("eax", name, eax_encrypt_authenticate_memory(i, key, ks, iv, 16, msg + 2000, 77, msg, 1001, out, tag, &n))) {
            put("eax", name, out, 1001);
            put("eax tag", name, tag, n);
         }
         n = sizeof tag;
         if (!failed("ocb3", name, ocb3_encrypt_authenticate_memory(i, key, ks, iv, 12, msg + 2000, 77, msg, 1001, out, tag, &n))) {
            put("ocb3", name, out, 1001);
            put("ocb3 tag", name, tag, n);
         }
         if (!failed("xts", name, xts_start(i, key, key + 64, ks, 0, &xts))) {
            if (!failed("xts", name, xts_encrypt(msg, 1001, out, iv, &xts))) put("xts", name, out, 1001);
            xts_done(&xts);
         }
      }
   }
}

static void streams(void)
{
   chacha_state chacha;
   rc4_state rc4;
   sober128_state sober;
   unsigned char tag[16];
   unsigned long n;
   int rounds;

   for (rounds = 8; rounds <= 20; rounds += 6) {
      char name[16];
      sprintf(name, "chacha%d", rounds);
      if (failed("stream", name, chacha_setup(&chacha, key, 32, rounds))) continue;
      chacha_ivctr64(&chacha, iv, 8, 7);
      chacha_crypt(&chacha, msg, 1001, out);
      put("stream", name, out, 1001);
      chacha_done(&chacha);
   }
   if (!failed("stream", "rc4", rc4_stream_setup(&rc4, key, 16))) {
      rc4_stream_crypt(&rc4, msg, 1001, out);
      put("stream", "rc4", out, 1001);
      rc4_stream_done(&rc4);
   }
   if (!failed("stream", "sober128", sober128_stream_setup(&sober, key, 16))) {
      sober128_stream_setiv(&sober, iv, 12);
      sober128_stream_crypt(&sober, msg, 1001, out);
      put("stream", "sober128", out, 1001);
      sober128_stream_done(&sober);
   }
   n = sizeof tag;
   if (!failed("mac", "poly1305", poly1305_memory(key, 32, msg, 1001, tag, &n))) put("mac", "poly1305", tag, n);
   n = 32;
   if (!failed("mac", "blake2s", blake2smac_memory(key, 32, msg, 1001, out, &n))) put("mac", "blake2s", out, n);
   n = 64;
   if (!failed("mac", "blake2b", blake2bmac_memory(key, 64, msg, 1001, out, &n))) put("mac", "blake2b", out, n);
   n = sizeof tag;
   if (!failed("aead", "chacha20poly1305", chacha20poly1305_memory(key, 32, iv, 12, msg + 2000, 77, msg, 1001, out, tag, &n,
                                                                  CHACHA20POLY1305_ENCRYPT))) {
      put("aead", "chacha20poly1305", out, 1001);
      put("aead tag", "chacha20poly1305", tag, n);
   }
}

static void generators(void)
{
   int i;
   for (i = 0; i < TAB_SIZE && prng_descriptor[i].name != NULL; i++) {
      const char *name = prng_descriptor[i].name;
      prng_state p;
      unsigned long n;
      if (strcmp(name, "sprng") == 0) continue; /* the system's generator */
      if (failed("prng start", name, prng_descriptor[i].start(&p))) continue;
      if (failed("prng entropy", name, prng_descriptor[i].add_entropy(msg + 500, 32, &p))) continue;
      if (failed("prng entropy", name, prng_descriptor[i].add_entropy(msg + 900, 32, &p))) continue;
      if (failed("prng ready", name, prng_descriptor[i].ready(&p))) continue;
      n = prng_descriptor[i].read(out, 100, &p);
      put("prng", name, out, n);
      n = prng_descriptor[i].read(out, 4000, &p);
      put("prng", name, out, n);
      n = sizeof out;
      if (!failed("prng export", name, prng_descriptor[i].pexport(out, &n, &p))) put("prng export", name, out, n);
      prng_descriptor[i].done(&p);
   }
}

static void encodings(void)
{
   unsigned long n, m, k;
   unsigned char der[512];
   void *a, *b, *c, *d;
   char digits[1024];
   crc32_state crc;
   adler32_state adler;
   int res;

   for (k = 0; k <= 301; k += 43) {
      n = sizeof out;
      if (failed("base64", "encode", base64_encode(msg + k, k, out, &n))) continue;
      printf("base64 %lu: %.*s\n", k, n > 72 ? 72 : (int)n, out);
      m = sizeof back;
      if (failed("base64", "decode", base64_decode(out, n, back, &m))) continue;
      printf("base64 %lu back: %s\n", k, m == k && memcmp(back, msg + k, k) == 0 ? "same" : "DIFFERENT");
      n = sizeof out;
      if (!failed("base64url", "encode", base64url_encode(msg + k, k, out, &n))) printf("base64url %lu: %.*s\n", k, n > 72 ? 72 : (int)n, out);
   }
   crc32_init(&crc);
   crc32_update(&crc, msg, 4096);
   crc32_finish(&crc, out, 4);
   put("checksum", "crc32", out, 4);
   adler32_init(&adler);
   adler32_update(&adler, msg, 4096);
   adler32_finish(&adler, out, 4);
   put("checksum", "adler32", out, 4);

   if (failed("mp", "init", mp_init_multi(&a, &b, &c, &d, NULL))) return;
   mp_2expt(a, 521);
   mp_sub_d(a, 1, a); /* 2^521 - 1 */
   mp_read_radix(b, "123456789abcdef0fedcba9876543210deadbeefcafebabe0123456789abcdef", 16);
   mp_set_int(c, 65537);
   mp_exptmod(b, c, a, d);
   mp_toradix(d, digits, 16);
   printf("mp exptmod: %s\n", digits);
   mp_invmod(b, a, d);
   mp_toradix(d, digits, 10);
   printf("mp invmod: %s\n", digits);
   mp_mul(b, d, c);
   mp_mod(c, a, c);
   mp_toradix(c, digits, 10);
   printf("mp mulmod back: %s\n", digits);
   mp_sqr(d, c);
   mp_div(c, b, c, d);
   mp_toradix(c, digits, 16);
   printf("mp div: %s\n", digits);
   mp_toradix(d, digits, 64);
   printf("mp rem: %s\n", digits);
   mp_gcd(a, d, c);
   mp_toradix(c, digits, 10);
   printf("mp gcd: %s, bits %d %d\n", digits, mp_count_bits(a), mp_count_bits(d));
   mp_prime_is_prime(a, 8, &res);
   printf("mp 2^521-1 prime: %d\n", res);
   mp_add_d(a, 2, c);
   mp_prime_is_prime(c, 8, &res);
   printf("mp 2^521+1 prime: %d\n", res);

   n = sizeof der;
   if (!failed("der", "sequence", der_encode_sequence_multi(der, &n,
          LTC_ASN1_INTEGER, 1UL, a, LTC_ASN1_SHORT_INTEGER, 1UL, &k, LTC_ASN1_OCTET_STRING, 20UL, msg,
          LTC_ASN1_IA5_STRING, 5UL, "hello", LTC_ASN1_NULL, 1UL, NULL, LTC_ASN1_EOL, 0UL, NULL))) {
      unsigned long sh = 0, len = 0;
      unsigned char oct[20], ia5[5];
      put("der", "sequence", der, n);
      if (!failed("der", "decode", der_decode_sequence_multi(der, n,
             LTC_ASN1_INTEGER, 1UL, d, LTC_ASN1_SHORT_INTEGER, 1UL, &sh, LTC_ASN1_OCTET_STRING, 20UL, oct,
             LTC_ASN1_IA5_STRING, 5UL, ia5, LTC_ASN1_NULL, 1UL, NULL, LTC_ASN1_EOL, 0UL, NULL))) {
         der_length_integer(d, &len);
         printf("der back: %s %lu %s %.5s, integer of %lu bytes\n", mp_cmp(a, d) == LTC_MP_EQ ? "same" : "DIFFERENT", sh,
                memcmp(oct, msg, 20) == 0 ? "same" : "DIFFERENT", (char *)ia5, len);
      }
   }
   mp_clear_multi(a, b, c, d, NULL);
}

static void public_keys(void)
{
   prng_state prng;
   int wprng = find_prng("chacha20"), stat, sizes[] = {24, 32, 48, 66};
   unsigned long n, m;
   unsigned char sig[1024], hash[32];
   rsa_key rsa;
   dsa_key dsa;
   dh_key dha, dhb;
   unsigned k;

   if (failed("pk", "generator", chacha20_prng_start(&prng))) return;
   chacha20_prng_add_entropy(msg + 1234, 40, &prng);
   chacha20_prng_ready(&prng);
   n = sizeof hash;
   hash_memory(sha256_idx, msg, 100, hash, &n);

   for (k = 512; k <= 1536; k += 512) {
      char name[16];
      sprintf(name, "rsa%u", k);
      if (failed("make", name, rsa_make_key(&prng, wprng, k / 8, 65537, &rsa))) continue;
      n = sizeof out;
      if (!failed("export", name, rsa_export(out, &n, PK_PRIVATE, &rsa))) put("private", name, out, n);
      n = sizeof out;
      if (!failed("export", name, rsa_export(out, &n, PK_PUBLIC | PK_STD, &rsa))) put("public", name, out, n);
      n = sizeof sig;
      if (!failed("sign v1.5", name, rsa_sign_hash_ex(hash, 32, sig, &n, LTC_PKCS_1_V1_5, NULL, 0, sha256_idx, 0, &rsa))) {
         put("signature v1.5", name, sig, n);
         stat = -1;
         rsa_verify_hash_ex(sig, n, hash, 32, LTC_PKCS_1_V1_5, sha256_idx, 0, &stat, &rsa);
         sig[n / 2] ^= 1;
         printf("verify v1.5 %s: %d", name, stat);
         rsa_verify_hash_ex(sig, n, hash, 32, LTC_PKCS_1_V1_5, sha256_idx, 0, &stat, &rsa);
         printf(", altered %d\n", stat);
      }
      n = sizeof sig;
      if (!failed("sign pss", name, rsa_sign_hash_ex(hash, 32, sig, &n, LTC_PKCS_1_PSS, &prng, wprng, sha256_idx, 8, &rsa))) {
         put("signature pss", name, sig, n);
         stat = -1;
         rsa_verify_hash_ex(sig, n, hash, 32, LTC_PKCS_1_PSS, sha256_idx, 8, &stat, &rsa);
         printf("verify pss %s: %d\n", name, stat);
      }
      n = sizeof out;
      if (!failed("encrypt oaep", name, rsa_encrypt_key_ex(msg, 16, out, &n, NULL, 0, &prng, wprng, find_hash("sha1"), LTC_PKCS_1_OAEP, &rsa))) {
         put("oaep", name, out, n);
         m = sizeof back;
         stat = -1;
         if (!failed("decrypt oaep", name, rsa_decrypt_key_ex(out, n, back, &m, NULL, 0, find_hash("sha1"), LTC_PKCS_1_OAEP, &stat, &rsa)))
            printf("oaep %s back: %d %s\n", name, stat, m == 16 && memcmp(back, msg, 16) == 0 ? "same" : "DIFFERENT");
      }
      rsa_free(&rsa);
   }

   for (k = 0; k < sizeof sizes / sizeof sizes[0]; k++) {
      ecc_key a, b;
      char name[16];
      sprintf(name, "ecc%d", sizes[k] * 8);
      if (failed("make", name, ecc_make_key(&prng, wprng, sizes[k], &a))) continue;
      if (failed("make", name, ecc_make_key(&prng, wprng, sizes[k], &b))) continue;
      n = sizeof out;
      if (!failed("export", name, ecc_ansi_x963_export(&a, out, &n))) put("public", name, out, n);
      n = sizeof out;
      if (!failed("export", name, ecc_export(out, &n, PK_PRIVATE, &b))) put("private", name, out, n);
      n = sizeof out;
      m = sizeof back;
      if (!failed("shared", name, ecc_shared_secret(&a, &b, out, &n)) && !failed("shared", name, ecc_shared_secret(&b, &a, back, &m))) {
         put("shared", name, out, n);
         printf("shared %s other way: %s\n", name, n == m && memcmp(out, back, n) == 0 ? "same" : "DIFFERENT");
      }
      n = sizeof sig;
      if (!failed("sign", name, ecc_sign_hash(hash, 32, sig, &n, &prng, wprng, &a))) {
         put("signature", name, sig, n);
         stat = -1;
         ecc_verify_hash(sig, n, hash, 32, &stat, &a);
         printf("verify %s: %d", name, stat);
         ecc_verify_hash(sig, n, hash, 32, &stat, &b);
         printf(", other key %d\n", stat);
      }
      ecc_free(&a);
      ecc_free(&b);
   }

   if (!failed("make", "dsa", dsa_make_key(&prng, wprng, 20, 128, &dsa))) {
      n = sizeof out;
      if (!failed("export", "dsa", dsa_export(out, &n, PK_PRIVATE, &dsa))) put("private", "dsa", out, n);
      n = sizeof sig;
      if (!failed("sign", "dsa", dsa_sign_hash(hash, 20, sig, &n, &prng, wprng, &dsa))) {
         put("signature", "dsa", sig, n);
         stat = -1;
         dsa_verify_hash(sig, n, hash, 20, &stat, &dsa);
         printf("verify dsa: %d", stat);
         hash[3] ^= 1;
         dsa_verify_hash(sig, n, hash, 20, &stat, &dsa);
         printf(", other hash %d\n", stat);
      }
      dsa_free(&dsa);
   }

   if (!failed("group", "dh", dh_set_pg_groupsize(192, &dha)) && !failed("group", "dh", dh_set_pg_groupsize(192, &dhb))) {
      if (!failed("make", "dh", dh_generate_key(&prng, wprng, &dha)) && !failed("make", "dh", dh_generate_key(&prng, wprng, &dhb))) {
         n = sizeof out;
         if (!failed("export", "dh", dh_export_key(out, &n, PK_PUBLIC, &dha))) put("public", "dh", out, n);
         n = sizeof out;
         m = sizeof back;
         if (!failed("shared", "dh", dh_shared_secret(&dha, &dhb, out, &n)) && !failed("shared", "dh", dh_shared_secret(&dhb, &dha, back, &m))) {
            put("shared", "dh", out, n);
            printf("shared dh other way: %s\n", n == m && memcmp(out, back, n) == 0 ? "same" : "DIFFERENT");
         }
      }
      dh_free(&dha);
      dh_free(&dhb);
   }
   n = chacha20_prng_read(out, 32, &prng);
   put("pk", "generator after", out, n);
}

int main(void)
{
   unsigned i;
   unsigned x = 0x12345678u;

   for (i = 0; i < sizeof msg; i++) {
      x = x * 1103515245u + 12345u;
      msg[i] = (unsigned char)(x >> 16);
   }
   for (i = 0; i < sizeof key; i++) key[i] = (unsigned char)(i * 7 + 3);
   for (i = 0; i < sizeof iv; i++) iv[i] = (unsigned char)(0xa5 ^ (i * 13));

   ltc_mp = ltm_desc;
   if (register_all_ciphers() != CRYPT_OK || register_all_hashes() != CRYPT_OK || register_all_prngs() != CRYPT_OK) {
      printf("registration failed\n");
      return 1;
   }
   sha256_idx = find_hash("sha256");
   chc_register(find_cipher("aes"));

   hashes();
   ciphers();
   streams();
   generators();
   encodings();
   public_keys();
   return 0;
}
