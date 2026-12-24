# Targets and prerequisites, internal macros, inference rules for suffixes of
# our own, and what is out of date: the setup gives every .src a time in the
# past, old.out an older one and stale.src a newer one than stale.out.
.SUFFIXES:
.SUFFIXES: .src .mid .out

.PHONY: all clean list

all: one.out two.out joined.txt stale.out old.out list

.src.mid:
	@echo "mid $< -> $@ ($*)"
	@cat $< > $@
	@echo "passed through $*" >> $@

.mid.out:
	@echo "out $< -> $@"
	@cat $< > $@

joined.txt: one.out two.out extra.src
	@echo "join $@ from $^ (newer: $?)"
	@cat $^ > $@

list:
	@echo "listing:"; cat joined.txt stale.out

clean:
	rm -f one.mid two.mid one.out two.out joined.txt stale.mid
