package main

import "path/filepath"

// Mbed TLS 3.6.2 as its Makefiles build it. "mbedtls" is the library's
// self-test with the default configuration, which has inline assembly for
// AArch64 (constant_time_impl.h, bn_mul.h). AES and GCM are done with the
// instructions of the processor where the compiler has the intrinsics of
// <arm_neon.h>, which gaston has not: the self-test says which it uses, and
// that is not compared. "mbedtls-no-asm" takes MBEDTLS_HAVE_ASM and
// MBEDTLS_AESCE_C out with the package's own switch, a user configuration
// file, and runs
//
//   - the self-tests of the library (30 suites);
//   - 28 programs of the package, on its test certificates, keys, requests
//     and revocation lists: they parse and write keys, sign and verify, make
//     certificate requests and certificates, verify chains, encrypt and
//     decrypt files, and run the examples of the PSA interface. With RSA and
//     with deterministic ECDSA what they write is the same in every run, and
//     it is compared;
//   - mbedtls-handshake.c, ours: a client and a server in one process make
//     14 connections of TLS 1.2 and 1.3 and 9 that must fail.
func mbedtls(name string, portable bool) program {
	lib := []string{"library/*.c", "3rdparty/everest/library/everest.c", "3rdparty/everest/library/x25519.c",
		"3rdparty/everest/library/Hacl_Curve25519_joined.c", "3rdparty/p256-m/p256-m_driver_entrypoints.c",
		"3rdparty/p256-m/p256-m/p256-m.c"}
	p := program{
		name: name, dir: "mbedtls-3.6.2", cflags: []string{"-D_FILE_OFFSET_BITS=64"},
		incs: []string{"gen", "include", "library", "tests/include", "3rdparty/everest/include",
			"3rdparty/everest/include/everest", "3rdparty/everest/include/everest/kremlib", "3rdparty/p256-m/p256-m/include",
			"3rdparty/p256-m/p256-m/include/p256-m", "3rdparty/p256-m/p256-m_driver_interface"},
		bins:  []binary{{"selftest", append([]string{"programs/test/selftest.c"}, lib...)}},
		setup: func(_, _, _ string) error { return nil },
		steps: []step{run("selftest")},
	}
	if !portable {
		p.steps[0] = p.steps[0].choosing(`(  (?:AES|GCM) note: )(?:using AESCE|built-in implementation)\.`)
		return p
	}
	p.cflags = append(p.cflags, `-DMBEDTLS_USER_CONFIG_FILE="mbedtls-user-config.h"`)
	p.gen = map[string]string{"mbedtls-user-config.h": "ours/mbedtls-no-asm.h"}
	for _, b := range []string{"hash/generic_sum", "hash/hello", "hash/md_hmac_demo", "cipher/cipher_aead_demo",
		"aes/crypt_and_hash", "pkey/key_app", "pkey/key_app_writer", "pkey/pk_sign", "pkey/pk_verify", "pkey/rsa_encrypt",
		"pkey/rsa_decrypt", "pkey/pk_encrypt", "pkey/pk_decrypt", "pkey/mpi_demo", "x509/cert_app", "x509/crl_app",
		"x509/req_app", "x509/cert_req", "psa/crypto_examples", "psa/hmac_demo", "psa/aead_demo", "psa/psa_constant_names",
		"psa/psa_hash", "ssl/ssl_context_info", "util/strerror", "util/pem2der"} {
		p.bins = append(p.bins, binary{filepath.Base(b), append([]string{"programs/" + b + ".c"}, lib...)})
	}
	p.bins = append(p.bins,
		binary{"query_compile_time_config", append([]string{"programs/test/query_compile_time_config.c", "programs/test/query_config.c"}, lib...)},
		binary{"cert_write", append([]string{"programs/x509/cert_write.c", "tests/src/helpers.c"}, lib...)},
		binary{"handshake", append([]string{"ours/mbedtls-handshake.c", "tests/src/certs.c"}, lib...)})
	p.setup = func(src, _, work string) error {
		if err := copyTree(filepath.Join(src, "framework", "data_files"), filepath.Join(work, "d")); err != nil {
			return err
		}
		return copyFiles(filepath.Join(src, "programs", "pkey", "rsa_p*.txt"), work)
	}

	const key = "hex:E76B2413958B00E193"
	const ca, caKey, pwd = "d/test-ca.crt", "d/test-ca.key", "PolarSSLTest"
	const from, to = "not_before=20250101000000", "not_after=20351231235959"
	p.steps = append(p.steps,
		run("handshake"),
		run("query_compile_time_config", "-l"),
		run("query_compile_time_config", "MBEDTLS_HAVE_ASM").failing(),
		run("query_compile_time_config", "MBEDTLS_SSL_PROTO_TLS1_3", "MBEDTLS_SSL_IN_CONTENT_LEN"),
		run("hello"), run("md_hmac_demo"), run("mpi_demo"), run("crypto_examples"), run("hmac_demo"), run("psa_hash"),
		run("generic_sum", "SHA256", "d/server5.crt", ca, "d/crl.pem"), run("generic_sum", "SHA512", ca),
		run("generic_sum", "SHA384", ca), run("generic_sum", "SHA224", ca), run("generic_sum", "SHA1", ca),
		run("generic_sum", "RIPEMD160", ca), run("generic_sum", "MD5", ca), run("generic_sum", "SHA3-224", ca),
		run("generic_sum", "SHA3-256", ca), run("generic_sum", "SHA3-384", ca), run("generic_sum", "SHA3-512", ca),
		run("generic_sum", "SHA256", "no-such-file").failing())
	for _, a := range []string{"aes128-gcm", "aes256-gcm", "aes128-gcm_8", "chachapoly"} {
		p.steps = append(p.steps, run("cipher_aead_demo", a), run("aead_demo", a))
	}
	for _, c := range []string{"AES-128-GCM", "AES-256-CTR", "CAMELLIA-192-CTR", "ARIA-128-CFB128", "AES-192-OFB",
		"CAMELLIA-256-GCM", "DES-EDE3-ECB"} {
		p.steps = append(p.steps, run("crypt_and_hash", "0", ca, "enc."+c, c, "SHA256", key),
			run("crypt_and_hash", "1", "enc."+c, "dec."+c, c, "SHA256", key))
		p.outputs = append(p.outputs, "enc."+c, "dec."+c)
	}
	p.steps = append(p.steps,
		run("crypt_and_hash", "1", "enc.AES-256-CTR", "dec.wrong", "AES-256-CTR", "SHA256", "hex:E76B2413958B00E194").failing(),
		run("crypt_and_hash", "0", ca, "enc.sha512", "AES-128-GCM", "SHA512", "a key that is text"),

		run("key_app", "mode=private", "filename=d/server5.key"), run("key_app", "mode=private", "filename=d/server2.key"),
		run("key_app", "mode=private", "filename="+caKey, "password="+pwd),
		run("key_app", "mode=private", "filename="+caKey, "password=wrong").failing(),
		run("key_app", "mode=private", "filename=d/rsa_pkcs8_pbes2_pbkdf2_2048_aes256cbc_sha384.pem", "password="+pwd),
		run("key_app", "mode=private", "filename=d/rsa_pkcs1_2048_aes256.pem", "password=testkey"),
		run("key_app", "mode=private", "filename=d/ec_521_prv.pem"), run("key_app", "mode=private", "filename=d/ec_bp512_prv.pem"),
		run("key_app", "mode=private", "filename=d/ec_x25519_prv.pem"), run("key_app", "mode=private", "filename=d/ec_prv.pk8.pw.pem", "password=polar").failing(),
		run("key_app", "mode=public", "filename=d/server1.pubkey"), run("key_app", "mode=public", "filename=d/ec_521_pub.pem"),
		run("key_app_writer", "mode=private", "filename=d/server5.key", "output_mode=public", "output_file=s5pub.pem"),
		run("key_app_writer", "mode=private", "filename=d/server1.key", "output_mode=private", "output_file=s1.der", "output_format=der"),
		run("key_app_writer", "mode=private", "filename=d/ec_521_prv.pem", "output_mode=private", "output_file=e521.pem", "output_format=pem"),
		run("key_app_writer", "mode=public", "filename=d/ec_bp512_pub.pem", "output_mode=public", "output_file=bp512.der", "output_format=der"),

		run("pk_sign", "d/server5.key", ca), run("pk_verify", "s5pub.pem", ca),
		run("pk_sign", "d/server1.key", "d/crl.pem"), run("pk_verify", "d/server1.pubkey", "d/crl.pem"),
		run("pk_verify", "d/server1.pubkey", ca).failing(),
		run("rsa_encrypt", "progtest plaintext"), run("rsa_decrypt"),
		run("pk_encrypt", "d/server1.pubkey", "pk plaintext"), run("pk_decrypt", "d/server1.key"),

		run("cert_req", "filename=d/server5.key", "output_file=req5.csr", "subject_name=CN=gaston.example,O=Progtest,C=NL",
			"san=DNS:gaston.example;IP:10.0.0.1;URI:http://x.example/a", "key_usage=digital_signature,key_agreement",
			"ns_cert_type=ssl_server", "md=SHA384"),
		run("cert_req", "filename=d/server1.key", "output_file=req1.csr", "subject_name=CN=rsa.example,O=Progtest,C=NL", "md=SHA256"),
		run("req_app", "filename=req5.csr"), run("req_app", "filename=req1.csr"),
		run("req_app", "filename=d/server1.req.sha256.ext"), run("req_app", "filename=d/server5.req.ku.sha1"),
		run("cert_write", "selfsign=1", "issuer_key="+caKey, "issuer_pwd="+pwd, "issuer_name=CN=Progtest CA,O=Progtest,C=NL", from, to,
			"is_ca=1", "max_pathlen=1", "serial=1", "md=SHA256", "key_usage=key_cert_sign,crl_sign", "output_file=ca.crt"),
		run("cert_write", "request_file=req5.csr", "issuer_crt=ca.crt", "issuer_key="+caKey, "issuer_pwd="+pwd, from, to,
			"serial_hex=0a1b2c", "md=SHA512", "ext_key_usage=serverAuth,clientAuth", "output_file=leaf5.crt"),
		run("cert_write", "request_file=req1.csr", "issuer_crt=d/test-ca2.crt", "issuer_key=d/test-ca2.key", from, to,
			"serial=77", "md=SHA384", "format=der", "output_file=leaf1.der"),
		run("cert_app", "mode=file", "filename=leaf5.crt", "ca_file=ca.crt"),
		run("cert_app", "mode=file", "filename=leaf1.der", "ca_file=d/test-ca2.crt"),
		run("cert_app", "mode=file", "filename=leaf5.crt", "ca_file=d/test-ca2.crt"),
		run("cert_app", "mode=file", "filename=d/server5.crt", "ca_file=d/test-ca2.crt"),
		run("cert_app", "mode=file", "filename=d/server5.crt", "ca_file=d/test-ca2.crt", "crl_file=d/crl-ec-sha256.pem"),
		run("cert_app", "mode=file", "filename=d/server1.crt", "ca_file="+ca, "crl_file=d/crl.pem"),
		run("cert_app", "mode=file", "filename=d/server9.crt", "ca_file="+ca),
		run("cert_app", "mode=file", "filename=d/cert_example_multi.crt"),
		run("cert_app", "mode=file", "filename=d/server1.allSubjectAltNames.crt"),
		run("cert_app", "mode=file", "filename=d/test-ca2-expired.crt", "ca_file=d/test-ca2-expired.crt"),
		run("cert_app", "mode=file", "filename=d/test-ca_cat12.crt"),
		run("crl_app", "filename=d/crl.pem"), run("crl_app", "filename=d/crl-ec-sha256.pem"),
		run("crl_app", "filename=d/crl-rsa-pss-sha512.pem"), run("crl_app", "filename=d/crl_cat_ec-rsa.pem"),
		run("pem2der", "filename=d/server5.crt", "output_file=s5.der"),

		run("psa_constant_names", "error", "-134", "-135", "0", "-149"),
		run("psa_constant_names", "alg", "0x06000609", "0x05500100", "0x03c00200", "0x09020300"),
		run("psa_constant_names", "type", "0x2400", "0x7112", "0x4112", "0x1001"), run("psa_constant_names", "usage", "0x3401"),
		// strerror exits with the low byte of the code.
		run("strerror", "-0x7880").failing(), run("strerror", "-0x2700"), run("strerror", "0x3b80").failing(),
		run("strerror", "-76").failing(),
		run("ssl_context_info", "-f", "d/base64/srv_def.txt"), run("ssl_context_info", "-d", "-f", "d/base64/cli_ciphersuite.txt"),
		run("ssl_context_info", "-d", "-f", "d/base64/srv_cid.txt"), run("ssl_context_info", "-d", "-f", "d/base64/def_bad_b64.txt"),
		run("ssl_context_info", "-d", "-f", "d/base64/v2.19.1.txt"), run("ssl_context_info", "-d", "-f", "d/base64/mfl_1024.txt"))
	p.outputs = append(p.outputs, "enc.sha512", "s5pub.pem", "s1.der", "e521.pem", "bp512.der", "d/test-ca.crt.sig", "d/crl.pem.sig",
		"req5.csr", "req1.csr", "ca.crt", "leaf5.crt", "leaf1.der", "s5.der")
	return p
}
