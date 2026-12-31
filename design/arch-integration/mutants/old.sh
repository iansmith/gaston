#!/bin/bash
# old.sh: which mutants do hostcheck and progtest see? In groups; see run.sh --old.
cd "$(dirname "$0")"
export MUTANT_BIN=${MUTANT_BIN:-} MUTANT_ORACLE=${MUTANT_ORACLE:-}
[ -n "$MUTANT_BIN" ] || unset MUTANT_BIN; [ -n "$MUTANT_ORACLE" ] || unset MUTANT_ORACLE
./run.sh --old adrp-range movw-check adr-classify ldst128-scale weak-condbr got-abs erratum-data adr-far copy-number copy-align copy-alias-weak gotpage15 tls-model-option relink-visibility loader-name loader-file static-tls-flag protected-preempted tlsdesc-relax-reg tlsdesc-not-relaxed tlsdesc-number tpoffset-align noplt-register tls-ie-add pie-defined
./run.sh --old uzp-trn stlxrb sysreg constraint-j modifier-a cfi-column cfi-cfa nop-fill tprel-lo12-128 reloc-name text-frame text-fcvt text-new-panic text-panic-says macro-sha3 profile machine neon-sqdmulh quad-rt lse-barrier smulh xword
