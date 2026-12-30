// macldsign.go — the linker for macOS signs what it writes (GAST-155).
//
// macOS on Apple's processors runs no program without a code signature: the
// system kills it as it starts. Nobody in particular has to have signed it.
// A signature without an identity ("ad hoc") is enough, which is a digest of
// each page of the file and nothing else: no certificate, no key, no time.
// The system checks a page against its digest when it loads it.
//
// The signature is the end of the file and of __LINKEDIT, and LC_CODE_SIGNATURE
// names it. It is a list of one thing ("super blob"), the code directory:
//
//	the header   which digest (SHA-256), of pages of 4 KiB; how much of the
//	             file it covers (all that is before the signature); where
//	             __TEXT is, and for a program that it is one; and
//	             the flags "ad hoc" and "signed by the linker"
//	the name     of the program or library: its file name, as the linker of
//	             a Mac has it
//	the digests  one of each page
//
// Its numbers are big-endian, unlike the rest of the file. The flag "signed
// by the linker" is for Apple's tools: strip and install_name_tool change the
// file, which makes the signature wrong, and where they see that flag they
// sign again themselves.
//
// It is plain computation: the same on a Linux host as on a Mac, and the same
// link gives the same signature.
package main

import (
	"crypto/sha256"
	"encoding/binary"
)

const (
	machoSigSuperBlob     = 0xfade0cc0 // CSMAGIC_EMBEDDED_SIGNATURE
	machoSigCodeDirectory = 0xfade0c02
	machoSigVersion       = 0x20400 // the code directory that says where __TEXT is
	machoSigAdhoc         = 0x00002 // CS_ADHOC
	machoSigLinkerSigned  = 0x20000 // CS_LINKER_SIGNED
	machoSigSHA256        = 2
	machoSigPageBits      = 12
	machoSigMainBinary    = 1 // CS_EXECSEG_MAIN_BINARY
	machoSigDirectoryLen  = 88
	machoSigHeaderLen     = 12 + 8 // the super blob, and its one entry
)

// macSignatureLen is the size of the signature of a file whose first size
// bytes it covers.
func macSignatureLen(size uint64, ident string) uint64 {
	pages := (size + 1<<machoSigPageBits - 1) >> machoSigPageBits
	return machoSigHeaderLen + machoSigDirectoryLen + uint64(len(ident)) + 1 + pages*sha256.Size
}

// macSign makes the signature of code, which is the file up to where the
// signature will be. textOff and textSize say where __TEXT is in the file,
// and program whether the file is one: a library and a plug-in are code of
// some program, and say nothing of themselves there.
func macSign(code []byte, ident string, textOff, textSize uint64, program bool) []byte {
	pages := (len(code) + 1<<machoSigPageBits - 1) >> machoSigPageBits
	identAt := machoSigDirectoryLen
	hashAt := identAt + len(ident) + 1
	dirLen := hashAt + pages*sha256.Size

	b := make([]byte, 0, machoSigHeaderLen+dirLen)
	u32 := func(vs ...uint32) {
		for _, v := range vs {
			b = binary.BigEndian.AppendUint32(b, v)
		}
	}
	u64 := func(vs ...uint64) {
		for _, v := range vs {
			b = binary.BigEndian.AppendUint64(b, v)
		}
	}
	u32(machoSigSuperBlob, uint32(machoSigHeaderLen+dirLen), 1)
	u32(0, machoSigHeaderLen) // the code directory, and where it is

	u32(machoSigCodeDirectory, uint32(dirLen), machoSigVersion, machoSigAdhoc|machoSigLinkerSigned)
	u32(uint32(hashAt), uint32(identAt))
	u32(0, uint32(pages)) // no digests of other things than pages
	u32(uint32(len(code)))
	b = append(b, sha256.Size, machoSigSHA256, 0, machoSigPageBits)
	u32(0, 0, 0, 0) // spare; no scatter; no team; spare
	u64(0)          // the size again, for a file of more than 4 GiB
	var what uint64
	if program {
		what = machoSigMainBinary
	}
	u64(textOff, textSize, what)
	b = append(append(b, ident...), 0)
	for at := 0; at < len(code); at += 1 << machoSigPageBits {
		sum := sha256.Sum256(code[at:min(at+1<<machoSigPageBits, len(code))])
		b = append(b, sum[:]...)
	}
	return b
}
