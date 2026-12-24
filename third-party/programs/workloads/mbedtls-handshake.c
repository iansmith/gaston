/* A workload for Mbed TLS under cmd/progtest: a client and a server of the
   library in one process, joined by two buffers in memory, make TLS 1.2 and
   TLS 1.3 connections with the test certificates of the package, send data
   both ways and close; and connections that must fail. What is printed does
   not depend on the random numbers of a connection: the version, the cipher
   suite, the results of the verifications, the peer's name, whether the data
   arrived, and the errors. */
#include "mbedtls/build_info.h"
#include "mbedtls/ssl.h"
#include "mbedtls/ssl_ciphersuites.h"
#include "mbedtls/entropy.h"
#include "mbedtls/ctr_drbg.h"
#include "mbedtls/x509_crt.h"
#include "mbedtls/pk.h"
#include "mbedtls/error.h"
#include "psa/crypto.h"
#include "test/certs.h"
#include <stdio.h>
#include <string.h>

enum { NONE, RSA, EC, MISSING };

typedef struct {
   unsigned char buf[1 << 16];
   size_t head, len;
} pipe_t;

typedef struct {
   pipe_t *in, *out;
} io_t;

static int io_send(void *ctx, const unsigned char *b, size_t n)
{
   pipe_t *p = ((io_t *)ctx)->out;
   if (p->head + p->len + n > sizeof p->buf) {
      memmove(p->buf, p->buf + p->head, p->len);
      p->head = 0;
   }
   if (p->len + n > sizeof p->buf) return MBEDTLS_ERR_SSL_WANT_WRITE;
   memcpy(p->buf + p->head + p->len, b, n);
   p->len += n;
   return (int)n;
}

static int io_recv(void *ctx, unsigned char *b, size_t n)
{
   pipe_t *p = ((io_t *)ctx)->in;
   if (p->len == 0) return MBEDTLS_ERR_SSL_WANT_READ;
   if (n > p->len) n = p->len;
   memcpy(b, p->buf + p->head, n);
   p->head += n;
   p->len -= n;
   if (p->len == 0) p->head = 0;
   return (int)n;
}

typedef struct {
   const char *name;
   mbedtls_ssl_protocol_version cli_min, cli_max, srv_min, srv_max;
   int suite;               /* 0: the library chooses */
   uint16_t cli_groups[3], srv_groups[3];
   int cli_cert;            /* the client's certificate, and the server asks for one; MISSING: it has none */
   const char *hostname;
   int cli_trusts;          /* NONE: both authorities; else that one alone */
   const char *cli_psk, *srv_psk;
   const char *alpn[3];
} test_case;

#define V12 MBEDTLS_SSL_VERSION_TLS1_2
#define V13 MBEDTLS_SSL_VERSION_TLS1_3
#define G(x) MBEDTLS_SSL_IANA_TLS_GROUP_##x

static const test_case cases[] = {
   {"ECDHE-RSA, AES-256-GCM, x25519", V12, V12, V12, V12, MBEDTLS_TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384, {G(X25519)}, {0}, NONE, "localhost"},
   {"ECDHE-ECDSA, ChaCha20-Poly1305, P-256", V12, V12, V12, V12, MBEDTLS_TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256, {G(SECP256R1)}, {0}, NONE, "localhost"},
   {"ECDHE-ECDSA, AES-128-CCM, P-384, client certificate", V12, V12, V12, V12, MBEDTLS_TLS_ECDHE_ECDSA_WITH_AES_128_CCM, {G(SECP384R1), G(SECP256R1)}, {0}, EC, "localhost"},
   {"DHE-RSA, AES-256-CBC, client certificate", V12, V12, V12, V12, MBEDTLS_TLS_DHE_RSA_WITH_AES_256_CBC_SHA256, {0}, {0}, RSA, "localhost"},
   {"RSA, Camellia-128-CBC", V12, V12, V12, V12, MBEDTLS_TLS_RSA_WITH_CAMELLIA_128_CBC_SHA256, {0}, {0}, NONE, "localhost"},
   {"ECDHE-RSA, ARIA-256-GCM, P-521, ALPN", V12, V12, V12, V12, MBEDTLS_TLS_ECDHE_RSA_WITH_ARIA_256_GCM_SHA384, {G(SECP521R1)}, {0}, NONE, "localhost", NONE, NULL, NULL, {"h2", "progtest/1"}},
   {"ECDHE-PSK, ChaCha20-Poly1305", V12, V12, V12, V12, MBEDTLS_TLS_ECDHE_PSK_WITH_CHACHA20_POLY1305_SHA256, {0}, {0}, NONE, "localhost", NONE, "a shared secret", "a shared secret"},
   {"PSK, AES-128-GCM", V12, V12, V12, V12, MBEDTLS_TLS_PSK_WITH_AES_128_GCM_SHA256, {0}, {0}, NONE, "localhost", NONE, "a shared secret", "a shared secret"},
   {"1.3, AES-128-GCM, x25519", V13, V13, V13, V13, MBEDTLS_TLS1_3_AES_128_GCM_SHA256, {G(X25519)}, {0}, NONE, "localhost"},
   {"1.3, AES-256-GCM, P-384, client certificate", V13, V13, V13, V13, MBEDTLS_TLS1_3_AES_256_GCM_SHA384, {G(SECP384R1)}, {0}, RSA, "localhost"},
   {"1.3, ChaCha20-Poly1305, another group asked for", V13, V13, V13, V13, MBEDTLS_TLS1_3_CHACHA20_POLY1305_SHA256, {G(X25519), G(SECP256R1)}, {G(SECP256R1)}, EC, "localhost"},
   {"1.3, AES-128-CCM, ffdhe2048, ALPN", V13, V13, V13, V13, MBEDTLS_TLS1_3_AES_128_CCM_SHA256, {G(FFDHE2048)}, {0}, NONE, "localhost", NONE, NULL, NULL, {"progtest/1"}},
   {"what the library chooses", V12, V13, V12, V13, 0, {0}, {0}, NONE, "localhost"},
   {"a client of 1.2 and 1.3, a server of 1.2", V12, V13, V12, V12, 0, {0}, {0}, NONE, "localhost"},
   {"a client of 1.3, a server of 1.2", V13, V13, V12, V12, 0, {0}, {0}, NONE, "localhost"},
   {"another host name", V12, V13, V12, V13, 0, {0}, {0}, NONE, "elsewhere.example"},
   {"an authority the client does not trust", V12, V12, V12, V12, MBEDTLS_TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384, {0}, {0}, NONE, "localhost", EC},
   {"an authority the client does not trust, 1.3", V13, V13, V13, V13, 0, {0}, {0}, NONE, "localhost", RSA},
   {"no group in common", V13, V13, V13, V13, 0, {G(X25519)}, {G(SECP384R1)}, NONE, "localhost"},
   {"two secrets", V12, V12, V12, V12, MBEDTLS_TLS_PSK_WITH_AES_128_GCM_SHA256, {0}, {0}, NONE, "localhost", NONE, "a shared secret", "another secret"},
   {"a client without the certificate that the server asks for", V12, V12, V12, V12, 0, {0}, {0}, MISSING, "localhost"},
   {"a client without the certificate that the server asks for, 1.3", V13, V13, V13, V13, 0, {0}, {0}, MISSING, "localhost"},
   {"two secrets, 1.3", V13, V13, V13, V13, 0, {0}, {0}, NONE, "localhost", NONE, "a shared secret", "another secret"},
};

static mbedtls_entropy_context entropy;
static mbedtls_ctr_drbg_context drbg;
static mbedtls_x509_crt cas, ca_rsa, ca_ec, srv_rsa, srv_ec, cli_rsa, cli_ec;
static mbedtls_pk_context srv_rsa_key, srv_ec_key, cli_rsa_key, cli_ec_key;
static pipe_t c2s, s2c;

static void fail(const char *what, int ret)
{
   char text[160];
   mbedtls_strerror(ret, text, sizeof text);
   printf("  %s: -0x%04x %s\n", what, (unsigned)-ret, text);
}

static int load(const char *what, mbedtls_x509_crt *crt, const char *pem, size_t len)
{
   int ret = mbedtls_x509_crt_parse(crt, (const unsigned char *)pem, len);
   if (ret != 0) fail(what, ret);
   return ret;
}

static int load_key(const char *what, mbedtls_pk_context *pk, const char *pem, size_t len)
{
   int ret = mbedtls_pk_parse_key(pk, (const unsigned char *)pem, len, NULL, 0, mbedtls_ctr_drbg_random, &drbg);
   if (ret != 0) fail(what, ret);
   return ret;
}

static void verification(const char *who, mbedtls_ssl_context *ssl)
{
   uint32_t flags = mbedtls_ssl_get_verify_result(ssl);
   const mbedtls_x509_crt *peer = mbedtls_ssl_get_peer_cert(ssl);
   char text[512];
   if (peer != NULL) {
      mbedtls_x509_dn_gets(text, sizeof text, &peer->subject);
      printf("  %s sees: %s, %s key of %u bits\n", who, text, mbedtls_pk_get_name(&peer->pk), (unsigned)mbedtls_pk_get_bitlen(&peer->pk));
   } else {
      printf("  %s sees no certificate\n", who);
   }
   if (flags == 0) {
      printf("  %s verified it\n", who);
   } else if (flags == 0xffffffffu) {
      printf("  %s has no result of a verification\n", who);
   } else {
      mbedtls_x509_crt_verify_info(text, sizeof text, "    ", flags);
      printf("  %s refuses it, flags %08x:\n%s", who, (unsigned)flags, text);
   }
}

/* transfer sends n bytes from one side and reads them on the other. */
static int transfer(const char *what, mbedtls_ssl_context *from, mbedtls_ssl_context *to, size_t n, unsigned seed)
{
   static unsigned char out[40000], in[40000];
   size_t sent = 0, got = 0, i;
   int ret, turns = 0;

   for (i = 0; i < n; i++) out[i] = (unsigned char)(seed + i * 31 + (i >> 8));
   while (got < n && turns++ < 10000) {
      if (sent < n) {
         ret = mbedtls_ssl_write(from, out + sent, n - sent);
         if (ret > 0) sent += (size_t)ret;
         else if (ret != MBEDTLS_ERR_SSL_WANT_READ && ret != MBEDTLS_ERR_SSL_WANT_WRITE) { fail(what, ret); return ret; }
      }
      ret = mbedtls_ssl_read(to, in + got, sizeof in - got);
      if (ret > 0) got += (size_t)ret;
      else if (ret != MBEDTLS_ERR_SSL_WANT_READ && ret != MBEDTLS_ERR_SSL_WANT_WRITE &&
               ret != MBEDTLS_ERR_SSL_RECEIVED_NEW_SESSION_TICKET) { fail(what, ret); return ret; }
   }
   printf("  %s: %lu bytes sent, %lu received, %s\n", what, (unsigned long)sent, (unsigned long)got,
          got == n && memcmp(in, out, n) == 0 ? "the same" : "DIFFERENT");
   return 0;
}

static void run(const test_case *t)
{
   mbedtls_ssl_config cconf, sconf;
   mbedtls_ssl_context cli, srv;
   io_t cio = {&s2c, &c2s}, sio = {&c2s, &s2c};
   int suites[2] = {t->suite, 0};
   int ret, cdone = 0, sdone = 0, turns, cret = 0, sret = 0;

   printf("%s\n", t->name);
   c2s.head = c2s.len = s2c.head = s2c.len = 0;
   mbedtls_ssl_config_init(&cconf);
   mbedtls_ssl_config_init(&sconf);
   mbedtls_ssl_init(&cli);
   mbedtls_ssl_init(&srv);

   if ((ret = mbedtls_ssl_config_defaults(&cconf, MBEDTLS_SSL_IS_CLIENT, MBEDTLS_SSL_TRANSPORT_STREAM, MBEDTLS_SSL_PRESET_DEFAULT)) != 0 ||
       (ret = mbedtls_ssl_config_defaults(&sconf, MBEDTLS_SSL_IS_SERVER, MBEDTLS_SSL_TRANSPORT_STREAM, MBEDTLS_SSL_PRESET_DEFAULT)) != 0) {
      fail("defaults", ret);
      goto out;
   }
   mbedtls_ssl_conf_rng(&cconf, mbedtls_ctr_drbg_random, &drbg);
   mbedtls_ssl_conf_rng(&sconf, mbedtls_ctr_drbg_random, &drbg);
   mbedtls_ssl_conf_min_tls_version(&cconf, t->cli_min);
   mbedtls_ssl_conf_max_tls_version(&cconf, t->cli_max);
   mbedtls_ssl_conf_min_tls_version(&sconf, t->srv_min);
   mbedtls_ssl_conf_max_tls_version(&sconf, t->srv_max);
   if (t->suite != 0) {
      mbedtls_ssl_conf_ciphersuites(&cconf, suites);
      mbedtls_ssl_conf_ciphersuites(&sconf, suites);
   }
   if (t->cli_groups[0] != 0) mbedtls_ssl_conf_groups(&cconf, t->cli_groups);
   if (t->srv_groups[0] != 0) mbedtls_ssl_conf_groups(&sconf, t->srv_groups);
   if (t->alpn[0] != NULL) {
      static const char *offered[] = {"progtest/1", "h2", NULL};
      mbedtls_ssl_conf_alpn_protocols(&cconf, (const char **)t->alpn);
      mbedtls_ssl_conf_alpn_protocols(&sconf, offered);
   }

   mbedtls_ssl_conf_authmode(&cconf, MBEDTLS_SSL_VERIFY_REQUIRED);
   mbedtls_ssl_conf_ca_chain(&cconf, t->cli_trusts == RSA ? &ca_rsa : t->cli_trusts == EC ? &ca_ec : &cas, NULL);
   mbedtls_ssl_conf_ca_chain(&sconf, &cas, NULL);
   if (t->srv_psk == NULL) {
      if ((ret = mbedtls_ssl_conf_own_cert(&sconf, &srv_rsa, &srv_rsa_key)) != 0 ||
          (ret = mbedtls_ssl_conf_own_cert(&sconf, &srv_ec, &srv_ec_key)) != 0) {
         fail("the server's certificates", ret);
         goto out;
      }
   }
   if (t->cli_cert != NONE) {
      mbedtls_ssl_conf_authmode(&sconf, MBEDTLS_SSL_VERIFY_REQUIRED);
      ret = t->cli_cert == RSA ? mbedtls_ssl_conf_own_cert(&cconf, &cli_rsa, &cli_rsa_key) :
            t->cli_cert == EC ? mbedtls_ssl_conf_own_cert(&cconf, &cli_ec, &cli_ec_key) : 0;
      if (ret != 0) {
         fail("the client's certificate", ret);
         goto out;
      }
   }
   if (t->cli_psk != NULL) {
      static const unsigned char id[] = "progtest";
      if ((ret = mbedtls_ssl_conf_psk(&cconf, (const unsigned char *)t->cli_psk, strlen(t->cli_psk), id, sizeof id - 1)) != 0 ||
          (ret = mbedtls_ssl_conf_psk(&sconf, (const unsigned char *)t->srv_psk, strlen(t->srv_psk), id, sizeof id - 1)) != 0) {
         fail("the shared secret", ret);
         goto out;
      }
   }

   if ((ret = mbedtls_ssl_setup(&cli, &cconf)) != 0 || (ret = mbedtls_ssl_setup(&srv, &sconf)) != 0 ||
       (ret = mbedtls_ssl_set_hostname(&cli, t->hostname)) != 0) {
      fail("setup", ret);
      goto out;
   }
   mbedtls_ssl_set_bio(&cli, &cio, io_send, io_recv, NULL);
   mbedtls_ssl_set_bio(&srv, &sio, io_send, io_recv, NULL);

   for (turns = 0; turns < 1000 && !(cdone && sdone); turns++) {
      if (!cdone) {
         cret = mbedtls_ssl_handshake(&cli);
         if (cret != MBEDTLS_ERR_SSL_WANT_READ && cret != MBEDTLS_ERR_SSL_WANT_WRITE) cdone = 1;
      }
      if (!sdone) {
         sret = mbedtls_ssl_handshake(&srv);
         if (sret != MBEDTLS_ERR_SSL_WANT_READ && sret != MBEDTLS_ERR_SSL_WANT_WRITE) sdone = 1;
      }
      /* One side has given up and the other has nothing more to read. */
      if (cdone && cret != 0 && !sdone && c2s.len == 0 && sret == MBEDTLS_ERR_SSL_WANT_READ) break;
      if (sdone && sret != 0 && !cdone && s2c.len == 0 && cret == MBEDTLS_ERR_SSL_WANT_READ) break;
   }
   if (cret == MBEDTLS_ERR_SSL_WANT_READ) printf("  the client's handshake: waiting for the server\n");
   else if (cret != 0) fail("the client's handshake", cret);
   if (sret == MBEDTLS_ERR_SSL_WANT_READ) printf("  the server's handshake: waiting for the client\n");
   else if (sret != 0) fail("the server's handshake", sret);
   if (t->srv_psk == NULL && (cret == 0 || mbedtls_ssl_get_verify_result(&cli) != 0)) verification("the client", &cli);
   if (t->cli_cert != NONE && (sret == 0 || mbedtls_ssl_get_verify_result(&srv) != 0)) verification("the server", &srv);
   if (cret != 0 || sret != 0) goto out;

   printf("  %s, %s", mbedtls_ssl_get_version(&cli), mbedtls_ssl_get_ciphersuite(&cli));
   if (strcmp(mbedtls_ssl_get_version(&cli), mbedtls_ssl_get_version(&srv)) != 0 ||
       strcmp(mbedtls_ssl_get_ciphersuite(&cli), mbedtls_ssl_get_ciphersuite(&srv)) != 0)
      printf(" (the server says %s, %s)", mbedtls_ssl_get_version(&srv), mbedtls_ssl_get_ciphersuite(&srv));
   printf("\n");
   if (t->alpn[0] != NULL) {
      const char *c = mbedtls_ssl_get_alpn_protocol(&cli), *s = mbedtls_ssl_get_alpn_protocol(&srv);
      printf("  application protocol: %s, %s\n", c ? c : "none", s ? s : "none");
   }
   if (transfer("to the server", &cli, &srv, 3, 1) != 0) goto out;
   if (transfer("to the client", &srv, &cli, 1000, 2) != 0) goto out;
   if (transfer("to the server", &cli, &srv, 40000, 3) != 0) goto out;
   if (transfer("to the client", &srv, &cli, 16385, 4) != 0) goto out;
   do ret = mbedtls_ssl_close_notify(&cli); while (ret == MBEDTLS_ERR_SSL_WANT_WRITE);
   if (ret != 0) fail("the client closes", ret);
   {
      unsigned char b[16];
      do ret = mbedtls_ssl_read(&srv, b, sizeof b); while (ret == MBEDTLS_ERR_SSL_RECEIVED_NEW_SESSION_TICKET);
      printf("  the server reads after the close: %s\n", ret == MBEDTLS_ERR_SSL_PEER_CLOSE_NOTIFY ? "the peer has closed" : "SOMETHING ELSE");
      if (ret != MBEDTLS_ERR_SSL_PEER_CLOSE_NOTIFY) fail("the server's read", ret);
   }
out:
   mbedtls_ssl_free(&cli);
   mbedtls_ssl_free(&srv);
   mbedtls_ssl_config_free(&cconf);
   mbedtls_ssl_config_free(&sconf);
}

int main(void)
{
   size_t i;
   int ret;

   if ((ret = (int)psa_crypto_init()) != 0) {
      printf("psa_crypto_init: %d\n", ret);
      return 1;
   }
   mbedtls_entropy_init(&entropy);
   mbedtls_ctr_drbg_init(&drbg);
   if ((ret = mbedtls_ctr_drbg_seed(&drbg, mbedtls_entropy_func, &entropy, (const unsigned char *)"progtest", 8)) != 0) {
      fail("seed", ret);
      return 1;
   }
   mbedtls_x509_crt_init(&cas);
   mbedtls_x509_crt_init(&ca_rsa);
   mbedtls_x509_crt_init(&ca_ec);
   mbedtls_x509_crt_init(&srv_rsa);
   mbedtls_x509_crt_init(&srv_ec);
   mbedtls_x509_crt_init(&cli_rsa);
   mbedtls_x509_crt_init(&cli_ec);
   mbedtls_pk_init(&srv_rsa_key);
   mbedtls_pk_init(&srv_ec_key);
   mbedtls_pk_init(&cli_rsa_key);
   mbedtls_pk_init(&cli_ec_key);
   if (load("the authorities", &cas, mbedtls_test_cas_pem, mbedtls_test_cas_pem_len) != 0 ||
       load("the RSA authority", &ca_rsa, mbedtls_test_ca_crt_rsa, mbedtls_test_ca_crt_rsa_len) != 0 ||
       load("the EC authority", &ca_ec, mbedtls_test_ca_crt_ec, mbedtls_test_ca_crt_ec_len) != 0 ||
       load("the server's RSA certificate", &srv_rsa, mbedtls_test_srv_crt_rsa, mbedtls_test_srv_crt_rsa_len) != 0 ||
       load("the server's EC certificate", &srv_ec, mbedtls_test_srv_crt_ec, mbedtls_test_srv_crt_ec_len) != 0 ||
       load("the client's RSA certificate", &cli_rsa, mbedtls_test_cli_crt_rsa, mbedtls_test_cli_crt_rsa_len) != 0 ||
       load("the client's EC certificate", &cli_ec, mbedtls_test_cli_crt_ec, mbedtls_test_cli_crt_ec_len) != 0 ||
       load_key("the server's RSA key", &srv_rsa_key, mbedtls_test_srv_key_rsa, mbedtls_test_srv_key_rsa_len) != 0 ||
       load_key("the server's EC key", &srv_ec_key, mbedtls_test_srv_key_ec, mbedtls_test_srv_key_ec_len) != 0 ||
       load_key("the client's RSA key", &cli_rsa_key, mbedtls_test_cli_key_rsa, mbedtls_test_cli_key_rsa_len) != 0 ||
       load_key("the client's EC key", &cli_ec_key, mbedtls_test_cli_key_ec, mbedtls_test_cli_key_ec_len) != 0)
      return 1;

   for (i = 0; i < sizeof cases / sizeof cases[0]; i++) run(&cases[i]);
   return 0;
}
