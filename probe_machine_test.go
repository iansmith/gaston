package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"slices"
)

// probe_machine_test.go: the probe itself, with as much of a kernel, a loader and
// a C library as its programs need. It reads the images as those would: by the
// program headers and the dynamic section alone. Memory has the protection that
// the segments say, so that code in data or a write to code ends the program.

type probeRegion struct {
	addr uint64
	data []byte
	w, x bool
}

// probeModule is a file in memory.
type probeModule struct {
	name               string
	base               uint64
	file               *elf.File
	dyn                map[elf.DynTag]uint64
	needed             []string
	tls                elf.ProgHeader
	tlsOff             uint64 // of its block, below the thread pointer
	symtab, strtab     uint64
	nsyms              uint32
	relroFrom, relroTo uint64
}

type probeMachine struct {
	regions []*probeRegion
	mods    []*probeModule
	regs    [8]uint64
	pc, tp  uint64
	exited  bool
	status  int64
	bound   []string // functions that were bound at their first call
	calls   map[uint64]int
	steps   int
	faulty  bool // it has the fault that probeRepairLink goes round
}

// Addresses at which the machine does something itself.
const (
	probeStop          = 0x7fff0000 // the end of call
	probeResolver      = 0x7fff0100
	probeTLSGetAddr    = 0x7fff0200
	probeTLSDescriptor = 0x7fff0300
	probeStackTop      = 0x7ffff0000000
	probeThread        = 0x7fff00010000
)

func newProbeMachine() *probeMachine {
	const stack = 1 << 20
	m := &probeMachine{calls: map[uint64]int{}, tp: probeThread}
	m.regions = append(m.regions, &probeRegion{addr: probeStackTop - stack, data: make([]byte, stack), w: true})
	m.regs[probeSP] = probeStackTop - 64
	return m
}

type probeFault string

func (f probeFault) Error() string { return string(f) }

func (m *probeMachine) fault(format string, args ...any) {
	where := ""
	for _, mod := range m.mods {
		if m.pc >= mod.base && m.pc < mod.base+1<<28 {
			where = fmt.Sprintf(" (%s+%#x)", mod.name, m.pc-mod.base)
		}
	}
	panic(probeFault(fmt.Sprintf("at %#x%s: %s", m.pc, where, fmt.Sprintf(format, args...))))
}

func (m *probeMachine) at(addr uint64, n int, what string) []byte {
	for _, r := range m.regions {
		if addr >= r.addr && addr-r.addr <= uint64(len(r.data)) && uint64(len(r.data))-(addr-r.addr) >= uint64(n) {
			if what == "write" && !r.w || what == "run" && !r.x {
				m.fault("%s at %#x, which the memory there does not allow", what, addr)
			}
			return r.data[addr-r.addr:][:n]
		}
	}
	m.fault("%s of %d bytes at %#x, where nothing is", what, n, addr)
	return nil
}

func (m *probeMachine) word(addr uint64) uint64 {
	return binary.LittleEndian.Uint64(m.at(addr, 8, "read"))
}
func (m *probeMachine) setWord(addr, v uint64) {
	binary.LittleEndian.PutUint64(m.at(addr, 8, "write"), v)
}
func (m *probeMachine) text(addr uint64) string {
	var out []byte
	for ; ; addr++ {
		if c := m.at(addr, 1, "read")[0]; c != 0 {
			out = append(out, c)
		} else {
			return string(out)
		}
	}
}

func (m *probeMachine) push(v uint64) {
	m.regs[probeSP] -= 8
	m.setWord(m.regs[probeSP], v)
}

func (m *probeMachine) pop() uint64 {
	v := m.word(m.regs[probeSP])
	m.regs[probeSP] += 8
	return v
}

// run runs until the program ends, or comes to probeStop.
func (m *probeMachine) run() (err error) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(probeFault)
			if !ok {
				panic(r)
			}
			err = f
		}
	}()
	for ; !m.exited && m.pc != probeStop; m.steps++ {
		if m.steps > 1<<20 {
			m.fault("the program does not end")
		}
		switch m.pc {
		case probeResolver:
			mod, index := m.mods[m.pop()], m.pop()
			at := mod.base + m.relaWord(mod, mod.dyn[elf.DT_JMPREL]+24*index)
			name, addr := m.lookup(mod, m.relaWord(mod, mod.dyn[elf.DT_JMPREL]+24*index+8)>>32, true)
			m.bound = append(m.bound, name)
			m.setWord(at, addr)
			m.pc = addr
		case probeTLSGetAddr:
			mod := m.mods[m.word(m.regs[1])-1]
			m.regs[0] = m.tp - mod.tlsOff + m.word(m.regs[1]+8)
			m.regs[1], m.regs[2], m.regs[3], m.regs[4], m.regs[5] = 0xdead, 0xdead, 0xdead, 0xdead, 0xdead
			m.pc = m.pop()
		case probeTLSDescriptor: // it gets its descriptor in r1, and changes nothing but r0
			m.regs[0] = m.word(m.regs[1] + 8)
			m.pc = m.pop()
		default:
			m.step()
		}
	}
	return nil
}

func (m *probeMachine) step() {
	op := m.at(m.pc, 1, "run")[0]
	size := probeFormSize[probeOps[op].form]
	i, err := probeDecode(m.at(m.pc, max(size, 1), "run"))
	if err != nil {
		m.fault("%v", err)
	}
	next := m.pc + uint64(i.size)
	to := next + uint64(i.n)
	r := &m.regs
	extend := func(v uint64, how byte) uint64 {
		shift := 64 - 8<<(how&3)
		if how&4 != 0 {
			return uint64(int64(v<<shift) >> shift)
		}
		return v << shift >> shift
	}
	load := func(addr uint64, how byte) uint64 {
		var b [8]byte
		copy(b[:], m.at(addr, 1<<(how&3), "read"))
		return extend(binary.LittleEndian.Uint64(b[:]), how)
	}
	store := func(addr, v uint64, size byte) {
		copy(m.at(addr, 1<<size, "write"), binary.LittleEndian.AppendUint64(nil, v))
	}
	call := func(addr uint64) {
		m.push(next)
		m.calls[addr]++
		next = addr
	}
	switch {
	case i.op >= opLd && i.op < opLd+7:
		r[i.a] = load(r[i.b]+uint64(i.n), i.op-opLd)
	case i.op >= opSt && i.op < opSt+4:
		store(r[i.b]+uint64(i.n), r[i.a], i.op-opSt)
	case i.op >= opLdp && i.op < opLdp+7:
		r[i.a] = load(to, i.op-opLdp)
	case i.op >= opStp && i.op < opStp+4:
		store(to, r[i.a], i.op-opStp)
	default:
		switch i.op {
		case opNop, opNop3:
		case opRet:
			next = m.pop()
		case opSys:
			if i.n != 0 {
				m.fault("no system call %d", i.n)
			}
			m.exited, m.status = true, int64(r[1])
		case opMov:
			r[i.a] = r[i.b]
		case opMovi, opMovi8:
			r[i.a] = uint64(i.n)
		case opAddi:
			r[i.a] += uint64(i.n)
			if m.faulty && m.pc%8 == probeFaultyAt {
				r[i.a]++
			}
		case opAdd:
			r[i.a] += r[i.b]
		case opExt:
			r[i.a] = extend(r[i.b], byte(i.n))
		case opLea, opTlsgd:
			r[i.a] = to
		case opLdg:
			r[i.a] = m.word(to)
		case opCall:
			call(to)
		case opCallr:
			call(r[i.a])
		case opJmp, opJmp8:
			next = to
		case opJmpr:
			next = r[i.a]
		case opJz, opJz8, opJnz, opJnz8:
			if (r[i.a] == 0) == (i.op == opJz || i.op == opJz8) {
				next = to
			}
		case opRdtp:
			r[i.a] = m.tp
		case opWrtp:
			m.tp = r[i.a]
		case opAddtp:
			r[i.a] += m.word(to)
		case opJmpm:
			next = m.word(to)
		case opPushi:
			m.push(uint64(i.n))
		case opPushm:
			m.push(m.word(to))
		case opPush:
			m.push(r[i.a])
		case opPop:
			r[i.a] = m.pop()
		default:
			m.fault("%v is not implemented", i)
		}
	}
	m.pc = next
}

// call calls a function and returns its result.
func (m *probeMachine) call(addr uint64, args ...uint64) (uint64, error) {
	copy(m.regs[1:], args)
	m.push(probeStop)
	m.pc = addr
	err := m.run()
	if err == nil && m.exited {
		err = fmt.Errorf("the program ended with %d", m.status)
	}
	return m.regs[0], err
}

// ── the kernel and the loader ─────────────────────────────────────────────

// load puts a file into memory.
func (m *probeMachine) load(path string, base uint64) (mod *probeModule, err error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if f.Machine != probeMachineID {
		return nil, fmt.Errorf("%s is for the machine %v", path, f.Machine)
	}
	defer func() {
		if r := recover(); r != nil {
			fault, ok := r.(probeFault)
			if !ok {
				panic(r)
			}
			err = fault
		}
	}()
	if f.Type == elf.ET_EXEC {
		base = 0
	}
	mod = &probeModule{name: path[bytes.LastIndexByte([]byte(path), '/')+1:], base: base, file: f, dyn: map[elf.DynTag]uint64{}}
	var end uint64
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_LOAD:
			if p.Align == 0 || p.Off%p.Align != p.Vaddr%p.Align || p.Filesz > p.Memsz {
				return nil, fmt.Errorf("%s: a segment that no kernel can map: %+v", path, p.ProgHeader)
			}
			if p.Memsz == 0 {
				continue
			}
			if p.Vaddr&^(p.Align-1) < end {
				return nil, fmt.Errorf("%s: two segments on one page at %#x", path, p.Vaddr)
			}
			end = p.Vaddr + p.Memsz
			r := &probeRegion{addr: base + p.Vaddr, data: make([]byte, p.Memsz), w: p.Flags&elf.PF_W != 0, x: p.Flags&elf.PF_X != 0}
			if r.w && r.x {
				return nil, fmt.Errorf("%s: a segment that is written and run", path)
			}
			if n, err := p.ReadAt(r.data[:p.Filesz], 0); uint64(n) != p.Filesz {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			m.regions = append(m.regions, r)
		case elf.PT_TLS:
			mod.tls = p.ProgHeader
		case elf.PT_GNU_RELRO:
			mod.relroFrom, mod.relroTo = base+p.Vaddr, base+p.Vaddr+p.Memsz
		}
	}
	for _, p := range f.Progs {
		if p.Type != elf.PT_DYNAMIC {
			continue
		}
		for at := base + p.Vaddr; m.word(at) != 0; at += 16 {
			mod.dyn[elf.DynTag(m.word(at))] = m.word(at + 8)
		}
		mod.symtab, mod.strtab = base+mod.dyn[elf.DT_SYMTAB], base+mod.dyn[elf.DT_STRTAB]
		mod.nsyms = binary.LittleEndian.Uint32(m.at(base+mod.dyn[elf.DT_HASH]+4, 4, "read"))
		for at := base + p.Vaddr; m.word(at) != 0; at += 16 {
			if elf.DynTag(m.word(at)) == elf.DT_NEEDED {
				mod.needed = append(mod.needed, m.text(mod.strtab+m.word(at+8)))
			}
		}
	}
	m.mods = append(m.mods, mod)
	return mod, nil
}

// probeSymbol is an entry of a dynamic symbol table.
type probeSymbol struct {
	mod         *probeModule
	name        string
	value, size uint64
	typ         elf.SymType
	bind        elf.SymBind
	defined     bool // or it has the address of a PLT entry, which counts but for a call
	here        bool
}

func (m *probeMachine) symbol(mod *probeModule, i uint64) probeSymbol {
	if i >= uint64(mod.nsyms) {
		m.fault("%s has no dynamic symbol %d", mod.name, i)
	}
	raw := m.at(mod.symtab+24*i, 24, "read")
	le := binary.LittleEndian
	return probeSymbol{mod: mod, name: m.text(mod.strtab + uint64(le.Uint32(raw))), value: le.Uint64(raw[8:]), size: le.Uint64(raw[16:]),
		typ: elf.SymType(raw[4] & 15), bind: elf.SymBind(raw[4] >> 4), defined: le.Uint16(raw[6:]) != 0 || le.Uint64(raw[8:]) != 0, here: le.Uint16(raw[6:]) != 0}
}

// find looks a name up as the loader does, by the hash table of each file in
// their order.
func (m *probeMachine) find(name string, not *probeModule, call bool) *probeSymbol {
	for _, mod := range m.mods {
		if mod == not || mod.nsyms == 0 {
			continue
		}
		table := func(i uint32) uint32 {
			return binary.LittleEndian.Uint32(m.at(mod.base+mod.dyn[elf.DT_HASH]+4*uint64(i), 4, "read"))
		}
		buckets := table(0)
		for i := table(2 + sysvHash(name)%buckets); i != 0; i = table(2 + buckets + i) {
			if s := m.symbol(mod, uint64(i)); s.name == name && s.defined && (s.here || !call) {
				return &s
			}
		}
	}
	return nil
}

// lookup returns the name and the address of a symbol that mod refers to.
func (m *probeMachine) lookup(mod *probeModule, index uint64, call bool) (string, uint64) {
	s := m.symbol(mod, index)
	if d := m.find(s.name, nil, call); d != nil {
		if d.typ == elf.STT_TLS {
			return s.name, d.value
		}
		return s.name, d.mod.base + d.value
	}
	switch {
	case s.name == "__tls_get_addr":
		return s.name, probeTLSGetAddr
	case s.bind != elf.STB_WEAK:
		m.fault("%s: undefined symbol '%s'", mod.name, s.name)
	}
	return s.name, 0
}

func (m *probeMachine) relaWord(mod *probeModule, off uint64) uint64 { return m.word(mod.base + off) }

// link does what the loader does when all files are in memory: thread-local
// storage, relocations and what is read-only then. The functions of the arrays
// run after that.
func (m *probeMachine) link() (err error) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(probeFault)
			if !ok {
				panic(r)
			}
			err = f
		}
	}()
	// Below the thread pointer: the executable first.
	below := uint64(0)
	for _, mod := range m.mods {
		if mod.tls.Memsz == 0 {
			continue
		}
		align := max(mod.tls.Align, 1)
		below += mod.tls.Memsz
		below += (-below - mod.tls.Vaddr) & (align - 1)
		mod.tlsOff = below
	}
	block := &probeRegion{addr: m.tp - below, data: make([]byte, below), w: true}
	for _, mod := range m.mods {
		if mod.tls.Memsz > 0 {
			copy(block.data[below-mod.tlsOff:], m.at(mod.base+mod.tls.Vaddr, int(mod.tls.Filesz), "read"))
		}
	}
	m.regions = append(m.regions, block)

	for i, mod := range slices.Backward(m.mods) {
		if len(mod.dyn) == 0 {
			continue
		}
		now := mod.dyn[elf.DT_FLAGS]&8 != 0
		for at := mod.dyn[elf.DT_RELA]; at < mod.dyn[elf.DT_RELA]+mod.dyn[elf.DT_RELASZ]; at += 24 {
			m.relocate(mod, at)
		}
		for at := mod.dyn[elf.DT_JMPREL]; at < mod.dyn[elf.DT_JMPREL]+mod.dyn[elf.DT_PLTRELSZ]; at += 24 {
			slot := mod.base + m.relaWord(mod, at)
			if uint32(m.relaWord(mod, at+8)) != rProbeJumpSlot {
				m.fault("%s: a relocation of type %d for the PLT", mod.name, uint32(m.relaWord(mod, at+8)))
			}
			if now {
				_, addr := m.lookup(mod, m.relaWord(mod, at+8)>>32, true)
				m.setWord(slot, addr)
			} else {
				m.setWord(slot, m.word(slot)+mod.base)
			}
		}
		if got := mod.dyn[elf.DT_PLTGOT]; got != 0 && !now {
			shape := tgt.link.(interface{ gotShape() probeGOT }).gotShape()
			m.setWord(mod.base+got+shape.module, uint64(i))
			m.setWord(mod.base+got+shape.resolver, probeResolver)
		}
	}
	for _, mod := range m.mods {
		m.protect(mod.relroFrom, mod.relroTo)
	}
	for _, mod := range slices.Backward(m.mods) {
		from := mod.base + mod.dyn[elf.DT_INIT_ARRAY]
		for at := from; at < from+mod.dyn[elf.DT_INIT_ARRAYSZ]; at += 8 {
			if _, err := m.call(m.word(at)); err != nil {
				return err
			}
		}
	}
	return nil
}

// protect makes memory read-only.
func (m *probeMachine) protect(from, to uint64) {
	for _, r := range m.regions {
		end := r.addr + uint64(len(r.data))
		if from >= to || from < r.addr || from >= end {
			continue
		}
		to = min(to, end) // the rest of the last page has nothing
		m.regions = append(m.regions, &probeRegion{addr: from, data: r.data[from-r.addr : to-r.addr], x: r.x},
			&probeRegion{addr: to, data: r.data[to-r.addr:], w: r.w, x: r.x})
		r.data = r.data[:from-r.addr]
		return
	}
}

func (m *probeMachine) relocate(mod *probeModule, at uint64) {
	slot, info, addend := mod.base+m.relaWord(mod, at), m.relaWord(mod, at+8), m.relaWord(mod, at+16)
	index := info >> 32
	// thread returns the file that has the object, and its offset there.
	thread := func() (*probeModule, uint64) {
		if index == 0 {
			return mod, addend
		}
		s := m.symbol(mod, index)
		if d := m.find(s.name, nil, false); d != nil && d.typ == elf.STT_TLS {
			return d.mod, d.value + addend
		}
		m.fault("%s: undefined thread-local symbol '%s'", mod.name, s.name)
		return nil, 0
	}
	switch typ := uint32(info); typ {
	case rProbe64, rProbeGlobDat:
		_, addr := m.lookup(mod, index, false)
		m.setWord(slot, addr+addend)
	case rProbeRelative:
		m.setWord(slot, mod.base+addend)
	case rProbeCopy:
		s := m.symbol(mod, index)
		from := m.find(s.name, mod, false)
		if from == nil || from.size != s.size {
			m.fault("%s: nothing to copy '%s' from", mod.name, s.name)
		}
		copy(m.at(slot, int(s.size), "write"), m.at(from.mod.base+from.value, int(s.size), "read"))
	case rProbeTPOff64:
		d, off := thread()
		m.setWord(slot, off-d.tlsOff)
	case rProbeTLSDescDyn:
		d, off := thread()
		m.setWord(slot, probeTLSDescriptor)
		m.setWord(slot+8, off-d.tlsOff)
	case rProbeDTPMod64:
		d, _ := thread()
		m.setWord(slot, uint64(slices.Index(m.mods, d)+1))
	case rProbeDTPOff64:
		_, off := thread()
		m.setWord(slot, off)
	default:
		m.fault("%s: a relocation of type %d for the loader", mod.name, typ)
	}
}

// address is that of a symbol that the files show each other.
func (m *probeMachine) address(name string) uint64 {
	if s := m.find(name, nil, false); s != nil {
		return s.mod.base + s.value
	}
	return 0
}

// runProbe runs an executable with its libraries, which paths names behind it, to
// its end. None but an executable at a fixed address is at the place that it was
// linked for.
func runProbe(paths ...string) (*probeMachine, error) { return newProbeMachine().start(paths...) }

func (m *probeMachine) start(paths ...string) (*probeMachine, error) {
	for i, path := range paths {
		if _, err := m.load(path, uint64(i+5)<<28); err != nil {
			return m, err
		}
	}
	if err := m.link(); err != nil {
		return m, err
	}
	m.pc = m.mods[0].base + m.mods[0].file.Entry
	if err := m.run(); err != nil {
		return m, err
	}
	return m, nil
}
