package main

// perlPackage builds Perl, whose extensions are libraries that it loads, and
// runs its test suite (scripts of workloads/ for the configure and the test
// step).
func perlPackage() pkg {
	return pkg{name: "perl", dir: "perl-5.38.4", config: configSource{headers: []string{"config.h"}}, steps: []step{
		{name: "configure", env: configurePIE, argv: []string{"sh", "-s"}, input: "buildsys-perl-config.sh"},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "test", argv: []string{"sh", "-s", "--", "{j}"}, input: "buildsys-perl-test.sh", wants: " files\n"},
	}}
}
