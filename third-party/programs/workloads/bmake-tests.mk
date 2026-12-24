# Runs the unit tests of bmake as the package's "make test" does, with the
# make that reads this file, in the directory unit-tests next to it:
#
#	./bmake -r -m / -f bmake-tests.mk
#
# The package's Makefile prints where it is and when it ran; this one prints
# what does not depend on either: how many tests ran, which failed, and
# tests.out, the output of every test after the package's own filter, which
# takes directories, process numbers and times out of it.

HERE:=		${.CURDIR}
SUITE=		${HERE}/unit-tests
LOG=		${HERE}/suite.log

all: .PHONY
	@mkdir -p ${HERE}/tmp
	@cd ${SUITE} && env TMPDIR=${HERE}/tmp MAKEFLAGS= ${.MAKE} -r -m / test > ${LOG} 2>&1; echo "the suite exits $$?"
	@echo "tests run: `grep -c '^#      test ' ${LOG}`"
	@grep -e '^Failed tests:' -e '^All tests passed' -e 'Skipping broken tests' ${LOG} | sed 's/.*warning: //'
	@cd ${SUITE} && for f in *.out; do echo "== $$f"; cat $$f; done > ${HERE}/tests.out
	@echo "outputs: `grep -c '^== ' ${HERE}/tests.out`"
