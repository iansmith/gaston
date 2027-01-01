# Run by gdb: goes through each function instruction by instruction. The caller
# is always main, with the stack pointer and the kept registers that it had.
import gdb

KEPT = ["sp", "x29"] + ["x%d" % i for i in range(19, 29)]


def caller():
    f = gdb.newest_frame().older()
    if f is None:
        return "nothing"
    d = [str(f.read_register("v%d" % i)["d"]["u"][0]) for i in range(8, 16)]
    return " ".join([str(f.name()), hex(int(f.pc()))] + [hex(int(f.read_register(r)) & (2**64 - 1)) for r in KEPT] + d)


for n, name in enumerate(gdb.parameter("args").split()):
    gdb.Breakpoint("*" + name, temporary=True)
    gdb.execute("continue" if n else "run", to_string=True)
    want, steps, bad = caller(), 0, 0
    if not want.startswith("main "):
        bad += 1
    while gdb.newest_frame().name() == name:
        now = caller()
        if now != want:
            bad += 1
            print("%s at %s:\n  %s, want\n  %s" % (name, gdb.execute("x/i $pc", to_string=True).strip(), now, want))
        gdb.execute("nexti", to_string=True)
        steps += 1
    print("%s: %d instructions, %d wrong" % (name, steps, bad))
