package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The test step of the openssl package asks OpenSSL's harness for the recipes
// of its slice and says of each what the harness said: passed, skipped, or
// neither, which is a failure whether the harness listed it or lost it.
func TestOpensslTestStep(t *testing.T) {
	for _, tool := range []string{"sh", "perl", "awk", "sed", "grep"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	// A harness that prints what TAP::Harness prints with HARNESS_JOBS, and
	// refuses a recipe that is not of the slice.
	harness := `use strict;
my %says = (test_sanity => "ok", test_internal_bn => "ok", test_rc5 => "skipped: rc5 is not supported by this OpenSSL build",
    test_errstr => "fails", test_bn => "lost", test_rsa => "ok", test_evp => "ok", test_sslapi => "ok");
print "Using HARNESS_JOBS=$ENV{HARNESS_JOBS}\n";
die "SRCTOP" unless $ENV{SRCTOP} eq "." && $ENV{BLDTOP} eq ".";
my @failed;
for my $name (@ARGV) {
    my ($file) = glob("test/recipes/*-$name.t");
    $file =~ s|.*/||;
    die "$name is not of the slice\n" unless $says{$name};
    if ($says{$name} eq "fails") {
        print "$file .. \nnot ok 1 - match\nDubious, test returned 73 (wstat 18688, 0x4900)\nFailed 73/137 subtests\n";
        push @failed, $file;
    } elsif ($says{$name} ne "lost") {
        # After what a failing recipe wrote, as with two at a time.
        print "# ------" if $name eq "test_rsa" || $name eq "test_rc5";
        print "$file ........ $says{$name}\n";
    }
}
print "\nTest Summary Report\n-------------------\n";
print "$_                 (Wstat: 18688 (exited 73) Tests: 137 Failed: 73)\n" for @failed;
print "Files=8, Tests=200, 1 wallclock secs\nResult: FAIL\n";
exit 1;
`
	files := map[string]string{"test/run_tests.pl": harness, "test/recipes/04-test_conf_data/x.cnf": "", "test/recipes/tconversion.pl": ""}
	for _, recipe := range []string{
		"00-prep_fipsmodule_cnf", "01-test_sanity", "02-test_errstr", "03-test_internal_bn", "05-test_rc5", "10-test_bn",
		"15-test_rsa", "15-test_genrsa", "15-test_dsaparam", "15-test_mp_rsa", "20-test_enc", "30-test_evp",
		"80-test_ssl_new", "90-test_sslapi", "90-test_threads",
	} {
		files["test/recipes/"+recipe+".t"] = ""
	}
	for name, text := range files {
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config{root: root, dir: t.TempDir(), timeout: time.Minute, jobs: 3}
	if err := os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps := opensslPackage().steps
	got := cfg.build(src, pkg{name: "openssl", steps: steps[len(steps)-1:]})
	var lines []string
	for _, r := range got {
		lines = append(lines, r.key()+" "+r.class)
	}
	want := []string{
		"openssl test PASS",
		"openssl test:01-test_sanity PASS",
		"openssl test:02-test_errstr FAIL",
		"openssl test:03-test_internal_bn PASS",
		"openssl test:05-test_rc5 SKIP",
		"openssl test:10-test_bn FAIL",
		"openssl test:15-test_rsa PASS",
		"openssl test:30-test_evp PASS",
		"openssl test:90-test_sslapi PASS",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	log, err := os.ReadFile(filepath.Join(cfg.dir, "log", "openssl-test.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Using HARNESS_JOBS=3\n", "Files=8, Tests=200", "\n8 recipes\n"} {
		if !strings.Contains(string(log), line) {
			t.Errorf("the log has no %q:\n%s", line, log)
		}
	}
}
