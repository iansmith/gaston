package main

import "sync"

// simdenc.go: the words of the vector instructions that the compiler emits.

var simdWords sync.Map // of the texts seen

// simdWord returns the word of the instruction text. The texts are the
// compiler's own, so that one the assembler refuses is a bug in it.
func simdWord(text string) uint32 {
	if w, ok := simdWords.Load(text); ok {
		return w.(uint32)
	}
	words := assemble(text).words
	if len(words) != 1 {
		panic("simdWord: " + text)
	}
	simdWords.Store(text, words[0])
	return words[0]
}
