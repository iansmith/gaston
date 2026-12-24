# Macros: the five assignments, substitution, nesting, the command line and
# the environment.
A = one two three
B := $(A) four
C ::= $(A:e=E)
D ?= default
D ?= ignored
E = $(F) late
F = bound
G += appended
G += again
SRC = a.c b.c dir/c.c
OBJ = $(SRC:.c=.o)
PAT = $(SRC:%.c=obj/%.o)
N = A
SHELLOUT != echo from the shell
X = $($(N))
LANG ?= not set

all:
	@echo "A=$(A)"
	@echo "B=$(B)"
	@echo "C=$(C)"
	@echo "D=$(D)"
	@echo "E=$(E)"
	@echo "G=$(G)"
	@echo "OBJ=$(OBJ)"
	@echo "PAT=$(PAT)"
	@echo "X=$(X)"
	@echo "SHELLOUT=$(SHELLOUT)"
	@echo "CMD=$(CMD) LANG=$(LANG)"
	@echo "target $@, dollar $$, undefined '$(UNDEFINED)'"
