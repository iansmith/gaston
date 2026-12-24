# gaston: same-as-gcc; gcc: "-std=gnu99 -funsigned-char"
# gcc prints "-std=gnu99 -funsigned-char", and so does gaston now. It printed an
# empty line, after "unrecognized command-line option '-S'" twice.
#
# Kbuild's cc-option (scripts/Kbuild.include) asks the compiler whether it
# takes an option by compiling nothing to assembly that it throws away:
#
#     $(CC) $(CFLAGS) <option> -S -o /dev/null -xc /dev/null
#
# gaston had no -S, so every answer was no, whatever the option, and BusyBox
# 1.36.1 was built with none of the 30 options its Makefile.flags asks about
# (-std=gnu99, -Wall, -Oz, -funsigned-char, -ffunction-sections,
# -fno-builtin-strlen, ...): another program than its authors asked for,
# without a word. -S with the output thrown away is now a whole compile that
# writes nothing (TestDriverAssemblyProbe); with any other output it is an
# error still, since no assembler reads gaston's assembly text.
#
# Run: CC="gaston -musl" sh cc-option-probe.sh
# (a script and not a C file: it is about the command line, and TestReductions
# compiles and runs programs).
taken=
for option in -std=gnu99 -funsigned-char; do
	if $CC $option -S -o /dev/null -xc /dev/null; then
		taken="$taken $option"
	fi
done
echo $taken
