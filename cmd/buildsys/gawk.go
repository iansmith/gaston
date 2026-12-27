package main

// gawkPackage builds GNU awk and runs its "make check" (a script of workloads/
// says what became of each test). Its extensions are libraries that it loads.
func gawkPackage() pkg {
	p := gnu("gawk", "gawk-5.3.1")
	// It adds -no-pie itself, for the memory that it can keep in a file.
	p.steps[0].env = []string{"CC={cc} -Wl,-Bdynamic"}
	p.steps[2] = step{name: "check", argv: []string{"sh", "-s", "--", "{j}"}, input: "buildsys-gawk-test.sh", wants: " tests\n"}
	return p
}
