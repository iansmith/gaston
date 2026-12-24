# Double-colon rules, a default rule, prefixes, includes, conditionals and a
# recursive call.
include pdpmake/part.mk
-include pdpmake/nosuch.mk

.DEFAULT:
	@echo "default rule for $@"

all: twice missing prefixes cond sub

twice::
	@echo "twice, first"
twice::
	@echo "twice, second"

prefixes:
	-@false
	@echo "after an ignored failure"
	+@echo "run even under -n"
	echo "echoed first"

ifdef INCLUDED
cond:
	@echo "INCLUDED is $(INCLUDED)"
else
cond:
	@echo "not included"
endif

ifeq ($(MODE),fast)
SPEED = quick
else ifeq ($(MODE),slow)
SPEED = careful
else
SPEED = plain
endif

sub:
	@echo "speed $(SPEED)"
	@$(MAKE) -f pdpmake/more.mk MODE=slow speed

speed:
	@echo "speed in the child: $(SPEED)"

fails:
	@echo "before the failure"
	@exit 3
	@echo "not reached"

after: fails
	@echo "not reached either"

other:
	@echo "independent of the failure"
