package main

import "testing"

// TestBitFieldNeighbours: the values after stores into bit-fields next to
// other members, as with gcc.
func TestBitFieldNeighbours(t *testing.T) {
	sameAsGcc(t, "testdata/bitfield_neighbours.c")
}

// TestBitFieldStoreUnits: the bytes that a store into a bit-field writes are
// those of the run of bit-fields that it is in, and of padding.
func TestBitFieldStoreUnits(t *testing.T) {
	bits := func(name string, t TypeKind, width int) *Node {
		return &Node{Kind: KindVarDecl, Name: name, Type: t, BitWidth: width}
	}
	char := func(name string) *Node { return &Node{Kind: KindVarDecl, Name: name, Type: TypeChar} }
	const none = -1 // the width of ":0"
	for _, c := range []struct {
		name    string
		members []*Node
		want    map[string][2]int // the bytes of the struct from, to
	}{
		{"in front of a char", []*Node{bits("a", TypeInt, 5), char("c")}, map[string][2]int{"a": {0, 1}}},
		{"behind a char", []*Node{char("c"), bits("a", TypeInt, 7), bits("b", TypeInt, 12)}, map[string][2]int{"a": {1, 2}, "b": {1, 4}}},
		{"alone", []*Node{bits("a", TypeInt, 5), bits("b", TypeInt, 20)}, map[string][2]int{"a": {0, 4}, "b": {0, 4}}},
		{"cut by :0", []*Node{bits("a", TypeInt, 5), bits("", TypeChar, none), bits("b", TypeInt, 3)}, map[string][2]int{"a": {0, 1}, "b": {1, 2}}},
		{"long", []*Node{bits("a", TypeUnsignedLong, 33), bits("b", TypeInt, 6), char("c")}, map[string][2]int{"a": {0, 5}, "b": {4, 5}}},
		{"between", []*Node{char("c"), bits("a", TypeInt, 9), char("d")}, map[string][2]int{"a": {1, 3}}},
		{"a unit of its own", []*Node{char("c"), char("d"), bits("a", TypeInt, 9)}, map[string][2]int{"a": {2, 4}}},
	} {
		var errs []string
		sd := buildStructDef(&Node{Kind: KindStructDef, Name: "s", Children: c.members}, &errs, map[string]*StructDef{})
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		for name, want := range c.want {
			f := sd.FindField(name)
			from, to, covered := sd.mustSize(), 0, 0
			for _, p := range storePieces(f) {
				size, _ := scalarSize(p.kind)
				at := f.mustOffset() + p.off
				if at%size != 0 {
					t.Errorf("%s: %s: a unit of %d bytes at %d", c.name, name, size, at)
				}
				from, to, covered = min(from, at), max(to, at+size), covered+p.n
			}
			if from < want[0] || to > want[1] || covered != f.BitWidth {
				t.Errorf("%s: a store into %s writes bytes %d to %d and %d bits, want %d to %d and %d", c.name, name, from, to, covered, want[0], want[1], f.BitWidth)
			}
		}
	}
}

// TestUnnamedBitFieldAttributes: "int : 3 __attribute__((aligned(8)));".
func TestUnnamedBitFieldAttributes(t *testing.T) {
	sameAsGcc(t, "testdata/bitfield_unnamed_attr.c")
}
