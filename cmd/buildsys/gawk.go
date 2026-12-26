package main

// gawkPackage builds GNU awk and runs its "make check" (a script of workloads/
// says what became of each test). --disable-extensions is gawk's switch for a
// static program: its extensions are libraries that it loads with dlopen.
func gawkPackage() pkg {
	p := gnu("gawk", "gawk-5.3.1", "--disable-extensions")
	p.steps[2] = step{name: "check", argv: []string{"sh", "-s", "--", "{j}"}, input: "buildsys-gawk-test.sh", wants: " tests\n"}
	return p
}
