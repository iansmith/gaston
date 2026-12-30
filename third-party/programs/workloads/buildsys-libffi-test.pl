# The check step of cmd/buildsys's libffi package, read by perl in the directory
# of the build with make's -j and the compiler as its arguments: libffi's test
# suite, which "make check" runs with DejaGnu, a program written in Expect. The
# host has neither, so this does what testsuite/lib/libffi.exp and the .exp file
# of each directory say for gcc on aarch64: every test is compiled with the
# options given there, at -O0 and at -O2, against the shared library, run, and
# its output compared with the regular expression of its dg-output lines. A test
# passes if the compiler says nothing (DejaGnu's "excess errors"), the program's
# status is 0 and its output matches. One line for each in the form that
# cmd/buildsys reads, "CLASS: name"; the status is 0, the tests that fail are in
# the baseline. The tests in C++ are skipped: the host has no compiler for them.
use strict;
use warnings;

my ($jobs, $cc) = @ARGV;
$jobs =~ s/^-j//;
# On a Mac the library is a .dylib, which a program finds by the name that
# "make install" gave it.
my $mac = $^O eq "darwin";
my $library = $mac ? "libffi.dylib" : "libffi.so";
my ($build) = glob("*/.libs/$library") or die "no $library\n";
$build =~ s{/\.libs/.*}{};
my $root = `pwd`;
chomp $root;
my $dir = "$root/$build";
my $suite = "$root/testsuite";
$ENV{LD_LIBRARY_PATH} = "$dir/.libs";

my $quiet = "-Wno-unused-variable -Wno-unused-parameter -Wno-unused-but-set-variable -Wno-uninitialized";
my @tests; # name, file, options
my $add = sub {
	my ($name, $file, $options) = @_;
	push @tests, ["$name$_", $file, "$options $_"] for "-O0", "-O2";
};
for my $i (1 .. 81) { $add->("bhaible/test-call.c-$i", "libffi.bhaible/test-call.c", "-DDGTEST=$i $quiet") }
for my $i (1 .. 80) { $add->("bhaible/test-callback.c-$i", "libffi.bhaible/test-callback.c", "-DDGTEST=$i $quiet") }
for my $d (qw(call closures complex go threads vector)) {
	for my $file (sort glob "$suite/libffi.$d/*.c $suite/libffi.$d/*.cc") {
		$file =~ s{^\Q$suite/\E}{};
		(my $name = $file) =~ s/^libffi\.//;
		$add->("$name", $file, "");
	}
}

# What of "target ..." is this machine.
my $system = $mac ? "darwin" : "linux";
sub here { my ($t) = @_; return $t !~ /target/ || $t =~ /target (\*-\*-$system|\{ ! (?!aarch64|\*))/ }

# The options are those of libffi.exp for the compiler and the system: clang
# does not know -Wno-psabi and says so, and a Mac has no library of threads
# apart from the C library, nor a "timeout" command.
my $clang = `$cc --version 2>&1` =~ /clang/;
my $warn = $clang ? "-W -Wall" : "-W -Wall -Wno-psabi";
my $libs = $mac ? "-Wno-unused-command-line-argument -Wl,-search_paths_first -lffi" : "-lffi -lpthread";
my $limit = $mac ? "perl -e 'alarm 120; exec \@ARGV'" : "timeout 120";

# go.exp runs its directory where <ffi.h> has closures for Go, which it has
# not for a system that keeps the register of their static chain for itself.
my $go = `echo '#include <ffi.h>\n#ifndef FFI_GO_CLOSURES\n#error none\n#endif' | $cc -E -I$dir/include -I$dir - 2>&1 >/dev/null` eq "";

sub run {
	my ($n, $file, $options) = @_;
	return "SKIP" if $file =~ /\.cc$/;
	return "SKIP" if $file =~ m{^libffi\.go/} && !$go;
	open my $f, "<", "$suite/$file" or die "$file: $!";
	my $text = do { local $/; <$f> };
	my $want = "";
	while ($text =~ /\{ (dg-[a-z-]+) (.*) \}/g) {
		my ($what, $rest) = ($1, $2);
		if ($what eq "dg-do") { return "SKIP" unless here($rest) }
		elsif ($what eq "dg-options") {
			my ($o) = $rest =~ /^(?:"([^"]*)"|\S+)/;
			$options .= " " . ($o // $rest) if here($rest);
		} elsif ($what eq "dg-output") {
			my ($o) = $rest =~ /^"((?:[^"\\]|\\.)*)"/;
			die "$file: $rest\n" unless defined $o;
			$o =~ s/\\(.)/$1 eq "n" ? "\n" : $1/ge; # as a string of Tcl's
			$want .= $o;
		}
	}
	my $exe = "$dir/testsuite/t$n";
	my $said = `cd $dir/testsuite && $cc $suite/$file $warn $options -I$dir/include -I$dir -I$root/include -L$dir/.libs $libs -o $exe 2>&1`;
	return "FAIL", "compile: $said" if $? or $said ne "";
	my $got = `cd $dir/testsuite && $limit $exe 2>&1`;
	my $status = $?;
	unlink $exe;
	return "FAIL", "status $status: $got" if $status;
	return "FAIL", "output: $got\nwant: $want" unless $got =~ /(?:$want)/; # empty, /$want/ would be the last pattern used
	return "PASS";
}

my @children;
for my $j (0 .. $jobs - 1) {
	my $pid = open my $pipe, "-|";
	die "fork: $!" unless defined $pid;
	if ($pid == 0) {
		for (my $n = $j; $n < @tests; $n += $jobs) {
			my ($name, $file, $options) = @{$tests[$n]};
			my ($class, $why) = run($n, $file, $options);
			if (defined $why) { $why =~ s/^/  /mg; print "$why\n" }
			print "$class: $name\n";
		}
		exit 0;
	}
	push @children, $pipe;
}
my $n = 0;
for my $pipe (@children) {
	while (<$pipe>) {
		print;
		$n++ if /^(?:PASS|FAIL|SKIP): /;
	}
}
print "$n tests\n";
exit($n == @tests ? 0 : 1);
