#!/bin/sh
# Populate the gitignored third-party/programs/src/ with the pinned release
# tarballs of cmd/progtest. Idempotent: a directory already there is left
# alone. The verified tarballs are kept in build/dl/.
#
#	fetch.sh                      # all of them
#	fetch.sh zlib-1.3.1 xz-5.4.7  # these directories only
set -eu

# The directories that are asked for; all of them if none is.
ONLY=" $* "
KNOWN=" "

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SRC=$ROOT/third-party/programs/src
DL=$ROOT/build/dl

die() { echo "fetch.sh: $*" >&2; exit 1; }

# A Mac has shasum, and not always sha256sum.
command -v sha256sum >/dev/null 2>&1 || sha256sum() { shasum -a 256 "$@"; }

mkdir -p "$DL" "$SRC"
# Some packages carry Go files (git's contrib/): a go.mod of its own keeps the
# sources out of gaston's module, so "go build ./..." and "go vet ./..." pass them by.
printf 'module programs-src\n' > "$SRC/go.mod"
TMP=$(mktemp -d "$DL/tmp.XXXXXX")
trap 'rm -rf "$TMP"' EXIT

# urls <url>: the places to get it from. Which one answers does not matter: the
# checksum decides.
urls() {
	echo "$1"
	case $1 in
	https://ftp.gnu.org/gnu/*)
		echo "https://mirrors.kernel.org/gnu/${1#https://ftp.gnu.org/gnu/}"
		echo "https://ftpmirror.gnu.org/gnu/${1#https://ftp.gnu.org/gnu/}"
		;;
	https://www.cpan.org/src/*)
		echo "https://cpan.metacpan.org/src/${1#https://www.cpan.org/src/}"
		;;
	https://download.savannah.gnu.org/releases/*)
		echo "https://download-mirror.savannah.gnu.org/releases/${1#https://download.savannah.gnu.org/releases/}"
		;;
	esac
}

# get <url> [-4]: into $TMP/dl. One that stalls for 30 seconds is given up.
get() {
	curl ${2:-} -fsSL --connect-timeout 20 --speed-limit 1000 --speed-time 30 -o "$TMP/dl" "$1"
}

# download <sha256> <url>: into $TMP/dl, from the first place that has it.
download() {
	for url in $(urls "$2"); do
		if get "$url" || get "$url" -4; then
			echo "$1  $TMP/dl" | sha256sum -c - >/dev/null 2>&1 && return
			echo "fetch.sh: checksum mismatch for $url, $(wc -c < "$TMP/dl") bytes" >&2
		else
			echo "fetch.sh: cannot download $url" >&2
		fi
	done
	return 1
}

# fetch <directory the tarball unpacks to> <file name> <sha256> <url>
fetch() {
	KNOWN="$KNOWN$1 "
	case $ONLY in "  " | *" $1 "*) ;; *) return 0 ;; esac
	dir=$1 tarball=$DL/$2 sum=$3
	if ! echo "$sum  $tarball" | sha256sum -c - >/dev/null 2>&1; then
		# Some sites do not answer at times, or send something else.
		for wait in 5 20 60 0; do
			download "$sum" "$4" && break
			[ $wait -gt 0 ] || die "$2: not to be had"
			echo "fetch.sh: $2: trying again in $wait seconds" >&2
			sleep $wait
		done
		mv "$TMP/dl" "$tarball"
	fi
	if [ -e "$SRC/$dir" ]; then
		echo "$dir: already present, left alone"
		return
	fi
	mkdir "$TMP/$dir.x"
	case $tarball in
	# Not every machine has a bzip2.
	*.bz2) python3 -I -m tarfile -e "$tarball" "$TMP/$dir.x" ;;
	*) tar -xf "$tarball" -C "$TMP/$dir.x" ;;
	esac
	mv "$TMP/$dir.x/$dir" "$SRC/$dir"
	echo "$dir: unpacked"
}

fetch lua-5.4.7 lua-5.4.7.tar.gz \
	9fbf5e28ef86c69858f6d3d34eccc32e911c1a28b4120ff3e84aaa70cfbf1e30 \
	https://www.lua.org/ftp/lua-5.4.7.tar.gz
fetch lua-5.4.7-tests lua-5.4.7-tests.tar.gz \
	8a4898ffe4c7613c8009327a0722db7a41ef861d526c77c5b46114e59ebf811e \
	https://www.lua.org/tests/lua-5.4.7-tests.tar.gz
fetch zlib-1.3.1 zlib-1.3.1.tar.gz \
	9a93b2b7dfdac77ceba5a558a580e74667dd6fede4585b91eefb60f03b72df23 \
	https://github.com/madler/zlib/releases/download/v1.3.1/zlib-1.3.1.tar.gz
fetch bzip2-1.0.8 bzip2-1.0.8.tar.gz \
	ab5a03176ee106d3f0fa90e381da478ddae405918153cca248e682cd0c4a2269 \
	https://sourceware.org/pub/bzip2/bzip2-1.0.8.tar.gz
fetch sqlite-autoconf-3460100 sqlite-autoconf-3460100.tar.gz \
	67d3fe6d268e6eaddcae3727fce58fcc8e9c53869bdd07a0c61e38ddf2965071 \
	https://sqlite.org/2024/sqlite-autoconf-3460100.tar.gz
fetch cJSON-1.7.18 cJSON-1.7.18.tar.gz \
	3aa806844a03442c00769b83e99970be70fbef03735ff898f4811dd03b9f5ee5 \
	https://github.com/DaveGamble/cJSON/archive/refs/tags/v1.7.18.tar.gz
fetch pigz-2.8 pigz-2.8.tar.gz \
	2f7f6a6986996d21cb8658535fff95f1c7107ddce22b5324f4b41890e2904706 \
	https://github.com/madler/pigz/archive/refs/tags/v2.8.tar.gz
fetch mujs-1.3.5 mujs-1.3.5.tar.gz \
	78a311ae4224400774cb09ef5baa2633c26971513f8b931d3224a0eb85b13e0b \
	https://mujs.com/downloads/mujs-1.3.5.tar.gz
fetch monocypher-4.0.2 monocypher-4.0.2.tar.gz \
	38d07179738c0c90677dba3ceb7a7b8496bcfea758ba1a53e803fed30ae0879c \
	https://monocypher.org/download/monocypher-4.0.2.tar.gz
fetch zstd-1.5.6 zstd-1.5.6.tar.gz \
	8c29e06cf42aacc1eafc4077ae2ec6c6fcb96a626157e0593d5e82a34fd403c1 \
	https://github.com/facebook/zstd/releases/download/v1.5.6/zstd-1.5.6.tar.gz
fetch xxHash-0.8.2 xxHash-0.8.2.tar.gz \
	baee0c6afd4f03165de7a4e67988d16f0f2b257b51d0e3cb91909302a26a79c4 \
	https://github.com/Cyan4973/xxHash/archive/refs/tags/v0.8.2.tar.gz
fetch libpng-1.6.43 libpng-1.6.43.tar.gz \
	fecc95b46cf05e8e3fc8a414750e0ba5aad00d89e9fdf175e94ff041caf1a03a \
	https://github.com/pnggroup/libpng/archive/refs/tags/v1.6.43.tar.gz
fetch quickjs-2024-01-13 quickjs-2024-01-13.tar.xz \
	3c4bf8f895bfa54beb486c8d1218112771ecfc5ac3be1036851ef41568212e03 \
	https://bellard.org/quickjs/quickjs-2024-01-13.tar.xz
fetch tcc-0.9.27 tcc-0.9.27.tar.bz2 \
	de23af78fca90ce32dff2dd45b3432b2334740bb9bb7b05bf60fdbfc396ceb9c \
	https://download.savannah.gnu.org/releases/tinycc/tcc-0.9.27.tar.bz2
fetch expat-2.6.2 expat-2.6.2.tar.gz \
	d4cf38d26e21a56654ffe4acd9cd5481164619626802328506a2869afab29ab3 \
	https://github.com/libexpat/libexpat/releases/download/R_2_6_2/expat-2.6.2.tar.gz
fetch pcre2-10.43 pcre2-10.43.tar.gz \
	889d16be5abb8d05400b33c25e151638b8d4bac0e2d9c76e9d6923118ae8a34e \
	https://github.com/PCRE2Project/pcre2/releases/download/pcre2-10.43/pcre2-10.43.tar.gz
fetch bearssl-0.6 bearssl-0.6.tar.gz \
	6705bba1714961b41a728dfc5debbe348d2966c117649392f8c8139efc83ff14 \
	https://bearssl.org/bearssl-0.6.tar.gz
fetch yaml-0.2.5 yaml-0.2.5.tar.gz \
	c642ae9b75fee120b2d96c712538bd2cf283228d2337df2cf2988e3c02678ef4 \
	https://pyyaml.org/download/libyaml/yaml-0.2.5.tar.gz
fetch bc-1.07.1 bc-1.07.1.tar.gz \
	62adfca89b0a1c0164c2cdca59ca210c1d44c3ffc46daf9931cf4942664cb02a \
	https://ftp.gnu.org/gnu/bc/bc-1.07.1.tar.gz
fetch lz4-1.10.0 lz4-1.10.0.tar.gz \
	537512904744b35e232912055ccf8ec66d768639ff3abe5788d90d792ec5f48b \
	https://github.com/lz4/lz4/releases/download/v1.10.0/lz4-1.10.0.tar.gz
fetch brotli-1.1.0 brotli-1.1.0.tar.gz \
	e720a6ca29428b803f4ad165371771f5398faba397edf6778837a18599ea13ff \
	https://github.com/google/brotli/archive/refs/tags/v1.1.0.tar.gz
fetch miniz-3.0.2 miniz-3.0.2.tar.gz \
	c4b4c25a4eb81883448ff8924e6dba95c800094a198dc9ce66a292ac2ef8e018 \
	https://github.com/richgel999/miniz/archive/refs/tags/3.0.2.tar.gz
fetch jpeg-9f jpegsrc.v9f.tar.gz \
	04705c110cb2469caa79fb71fba3d7bf834914706e9641a4589485c1f832565b \
	https://www.ijg.org/files/jpegsrc.v9f.tar.gz
fetch stb-21866938dc8288aec83f31bb02e655a0d3847cd7 stb-21866938.tar.gz \
	53acae7521c3456309e5ca44a738819040e2c458b1a8e808d2950abbea5e146c \
	https://github.com/nothings/stb/archive/21866938dc8288aec83f31bb02e655a0d3847cd7.tar.gz
fetch onig-6.9.9 onig-6.9.9.tar.gz \
	60162bd3b9fc6f4886d4c7a07925ffd374167732f55dce8c491bfd9cd818a6cf \
	https://github.com/kkos/oniguruma/releases/download/v6.9.9/onig-6.9.9.tar.gz
fetch sbase-0.1 sbase-0.1.tar.gz \
	86f6bb67bcc7df3ba7a3f11da72eaeb2cf58c23e9a35a7dbcd316395d934c634 \
	https://dl.suckless.org/sbase/sbase-0.1.tar.gz
fetch libtommath-1.3.0 ltm-1.3.0.tar.xz \
	296272d93435991308eb73607600c034b558807a07e829e751142e65ccfa9d08 \
	https://github.com/libtom/libtommath/releases/download/v1.3.0/ltm-1.3.0.tar.xz
fetch oksh-7.5 oksh-7.5.tar.gz \
	40b895c3f8e9311bfe2b230e9b3786712550ef488ced33bfd7cd3f89fceeed5d \
	https://github.com/ibara/oksh/releases/download/oksh-7.5/oksh-7.5.tar.gz
fetch pdpmake-2.0.3 pdpmake-2.0.3.tar.gz \
	92fe09b614ebe94de25154b383cc136b07f75e26d5e2febf27a343c4b8fa18ad \
	https://github.com/rmyorston/pdpmake/archive/refs/tags/2.0.3.tar.gz
fetch byacc-20240109 byacc-20240109.tgz \
	f2897779017189f1a94757705ef6f6e15dc9208ef079eea7f28abec577e08446 \
	https://invisible-mirror.net/archives/byacc/byacc-20240109.tgz
fetch dash-0.5.12 dash-0.5.12.tar.gz \
	6a474ac46e8b0b32916c4c60df694c82058d3297d8b385b74508030ca4a8f28a \
	http://gondor.apana.org.au/~herbert/dash/files/dash-0.5.12.tar.gz
fetch bmake bmake-20230723.tar.gz \
	c42a0d951ba23f7665331309fbbe21edc01136a23cb9416850b4315be5fb5904 \
	http://distcache.freebsd.org/ports-distfiles/bmake-20230723.tar.gz
fetch jq-1.7.1 jq-1.7.1.tar.gz \
	478c9ca129fd2e3443fe27314b455e211e0d8c60bc8ff7df703873deeee580c2 \
	https://github.com/jqlang/jq/releases/download/jq-1.7.1/jq-1.7.1.tar.gz
fetch libtomcrypt-1.18.2 crypt-1.18.2.tar.xz \
	96ad4c3b8336050993c5bc2cf6c057484f2b0f9f763448151567fbab5e767b84 \
	https://github.com/libtom/libtomcrypt/releases/download/v1.18.2/crypt-1.18.2.tar.xz
fetch mbedtls-3.6.2 mbedtls-3.6.2.tar.bz2 \
	8b54fb9bcf4d5a7078028e0520acddefb7900b3e66fec7f7175bb5b7d85ccdca \
	https://github.com/Mbed-TLS/mbedtls/releases/download/mbedtls-3.6.2/mbedtls-3.6.2.tar.bz2
# BusyBox is built by cmd/buildsys, with its own Makefile.
fetch busybox-1.36.1 busybox-1.36.1.tar.bz2 \
	b8cc24c9574d809e7279c3be349795c5d5ceb6fdf19ca709f80cde50e47de314 \
	https://busybox.net/downloads/busybox-1.36.1.tar.bz2
# git is built by cmd/buildsys, with its own Makefile. The checksum is the one
# of kernel.org's sha256sums.asc, whose signature was not checked.
fetch git-2.45.2 git-2.45.2.tar.xz \
	51bfe87eb1c02fed1484051875365eeab229831d30d0cec5d89a14f9e40e9adb \
	https://mirrors.edge.kernel.org/pub/software/scm/git/git-2.45.2.tar.xz
# OpenSSL is built by cmd/buildsys, with its own Configure. The checksum is the
# one of the release's .sha256 file.
fetch openssl-3.0.15 openssl-3.0.15.tar.gz \
	23c666d0edf20f14249b3d8f0368acaee9ab585b09e1de82107c66e1f3ec9533 \
	https://github.com/openssl/openssl/releases/download/openssl-3.0.15/openssl-3.0.15.tar.gz
# The packages of cmd/buildsys that progtest does not compile. The checksums are
# of tarballs whose GNU signatures verified against gnu-keyring.gpg.
fetch sed-4.9 sed-4.9.tar.xz \
	6e226b732e1cd739464ad6862bd1a1aba42d7982922da7a53519631d24975181 \
	https://ftp.gnu.org/gnu/sed/sed-4.9.tar.xz
fetch grep-3.11 grep-3.11.tar.xz \
	1db2aedde89d0dea42b16d9528f894c8d15dae4e190b59aecc78f5a951276eab \
	https://ftp.gnu.org/gnu/grep/grep-3.11.tar.xz
fetch make-4.4.1 make-4.4.1.tar.gz \
	dd16fb1d67bfab79a72f5e8390735c49e3e8e70b4945a15ab1f81ddb78658fb3 \
	https://ftp.gnu.org/gnu/make/make-4.4.1.tar.gz
fetch diffutils-3.10 diffutils-3.10.tar.xz \
	90e5e93cc724e4ebe12ede80df1634063c7a855692685919bfe60b556c9bd09e \
	https://ftp.gnu.org/gnu/diffutils/diffutils-3.10.tar.xz
fetch gzip-1.13 gzip-1.13.tar.xz \
	7454eb6935db17c6655576c2e1b0fabefd38b4d0936e0f87f48cd062ce91a057 \
	https://ftp.gnu.org/gnu/gzip/gzip-1.13.tar.xz
# Signed by Lasse Collin; the signature verified against the key on tukaani.org.
# 5.4.6 was released by the author of the backdoor of 5.6.
fetch xz-5.4.7 xz-5.4.7.tar.xz \
	016182c70bb5c7c9eb3465030e3a7f6baa25e17b0e8c0afe92772e6021843ce2 \
	https://github.com/tukaani-project/xz/releases/download/v5.4.7/xz-5.4.7.tar.xz
fetch tar-1.35 tar-1.35.tar.xz \
	4d62ff37342ec7aed748535323930c7cf94acf71c3591882b26a7ea50f3edc16 \
	https://ftp.gnu.org/gnu/tar/tar-1.35.tar.xz
# Its GNU signature is good, made with a key that has expired since.
fetch ncurses-6.4 ncurses-6.4.tar.gz \
	6931283d9ac87c5073f30b6290c4c75f21632bb4fc3603ac8100812bed248159 \
	https://ftp.gnu.org/gnu/ncurses/ncurses-6.4.tar.gz
# Signed by Daniel Stenberg; the key is the one on daniel.haxx.se.
fetch curl-8.24.0 curl-8.24.0.tar.xz \
	fc2186817a3966cc99567da5d7284bcd5ed0538d654a634f666ebeeeebe4b174 \
	https://curl.se/download/curl-8.24.0.tar.xz
# Its GNU signature verified against gnu-keyring.gpg.
fetch coreutils-9.5 coreutils-9.5.tar.xz \
	cd328edeac92f6a665de9f323c93b712af1858bc2e0d88f3f7100469470a1b8a \
	https://ftp.gnu.org/gnu/coreutils/coreutils-9.5.tar.xz
# CPython, built by cmd/buildsys. The sum is the one in python.org's SPDX
# document of the file (the same URL with .spdx.json after it).
fetch Python-3.12.7 Python-3.12.7.tar.xz \
	24887b92e2afd4a2ac602419ad4b596372f67ac9b077190f459aba390faf5550 \
	https://www.python.org/ftp/python/3.12.7/Python-3.12.7.tar.xz
# Perl, built by cmd/buildsys. The sum is cpan.org's (the URL with .sha256.txt),
# and that of the CHECKSUMS file of its author's directory there.
fetch perl-5.38.4 perl-5.38.4.tar.xz \
	f6777e856b22460e8091f9524593e93299f421cc23dbd408d3f5ed3328d357a7 \
	https://www.cpan.org/src/5.0/perl-5.38.4.tar.xz
# GNU awk, built by cmd/buildsys. Its GNU signature verified against
# gnu-keyring.gpg, as did those of findutils and patch.
fetch gawk-5.3.1 gawk-5.3.1.tar.xz \
	694db764812a6236423d4ff40ceb7b6c4c441301b72ad502bb5c27e00cd56f78 \
	https://ftp.gnu.org/gnu/gawk/gawk-5.3.1.tar.xz
fetch findutils-4.10.0 findutils-4.10.0.tar.xz \
	1387e0b67ff247d2abde998f90dfbf70c1491391a59ddfecb8ae698789f0a4f5 \
	https://ftp.gnu.org/gnu/findutils/findutils-4.10.0.tar.xz
fetch patch-2.7.6 patch-2.7.6.tar.xz \
	ac610bda97abe0d9f6b7c963255a11dcb196c25e337c61f94e4778d632f1d8fd \
	https://ftp.gnu.org/gnu/patch/patch-2.7.6.tar.xz
# Guile and what it is made of, built by cmd/buildsys. The GNU signatures of
# m4, GMP (by a key that has expired since), libunistring and Guile verified
# against gnu-keyring.gpg.
fetch m4-1.4.21 m4-1.4.21.tar.xz \
	f25c6ab51548a73a75558742fb031e0625d6485fe5f9155949d6486a2408ab66 \
	https://ftp.gnu.org/gnu/m4/m4-1.4.21.tar.xz
fetch gmp-6.3.0 gmp-6.3.0.tar.xz \
	a3c2b80201b89e68616f4ad30bc66aee4927c3ce50e33929ca819d5c43538898 \
	https://ftp.gnu.org/gnu/gmp/gmp-6.3.0.tar.xz
fetch libunistring-1.5 libunistring-1.5.tar.xz \
	fe89007a8a414ae4790b816b86859e877d3ab135db3c37f06541ff7e85ac344b \
	https://ftp.gnu.org/gnu/libunistring/libunistring-1.5.tar.xz
fetch guile-3.0.12 guile-3.0.12.tar.gz \
	7b3cc6a18ebbf29b8e0ca6265a0353ee92c42f52ce8fc9648bfc94cb8d99ae2a \
	https://ftp.gnu.org/gnu/guile/guile-3.0.12.tar.gz
# The checksums of these two are GitHub's of the releases' files.
fetch libffi-3.8.3 libffi-3.8.3.tar.gz \
	ec4eced49619165c5a18a66b00a0a501250e74eb1b0e7b6547c8beabf95a98e2 \
	https://github.com/libffi/libffi/releases/download/v3.8.3/libffi-3.8.3.tar.gz
fetch gc-8.2.12 gc-8.2.12.tar.gz \
	42e5194ad06ab6ffb806c83eb99c03462b495d979cda782f3c72c08af833cd4e \
	https://github.com/bdwgc/bdwgc/releases/download/v8.2.12/gc-8.2.12.tar.gz
# Neither a signature nor a checksum of its author's: this one is Homebrew's too.
fetch pkgconf-3.0.11 pkgconf-3.0.11.tar.xz \
	d0cd841bc8e55b9da888106c00dc256d05b7d1d8e5a46f4be4eb4c5125bd2dc4 \
	https://distfiles.ariadne.space/pkgconf/pkgconf-3.0.11.tar.xz

# What was asked for and is none of these.
for asked in "$@"; do
	case $KNOWN in *" $asked "*) ;; *) die "$asked: not a directory of sources that this script fetches" ;; esac
done
