#!/bin/bash
export PATH=$PATH:/usr/local/go/bin
S=$(dirname "$(readlink -f "$0")"); n=$1; d=$S/mutf/$n
go test -p 1 -overlay $d/o.json -c -o $d/t . 2>$d/build || { echo "$n BUILD FAILED: $(head -3 $d/build)" >$d/res; exit; }
export GOFLAGS=-overlay=$d/o.json
$d/t -test.run 'TestProbe|TestTarget|TestVAListOfTarget' >$d/new 2>&1
timeout 200 $d/t -test.short -test.run 'TestHalf$|TestHasOp|TestAttr|TestCompilerHeaders|TestUnsupportedCompilerHeaders|TestPredefinedMacro|TestUnnamedBitField|TestBitFieldStoreUnits|TestMultiCharConstants|TestUnknownPragmas|TestBuiltinSetjmp|TestVectorDiagnostics|TestInstrument|TestCharSign|TestLimits' >$d/arm 2>&1
echo "$n | new: $(grep -E '^ *--- FAIL' $d/new | sed 's/ *--- FAIL: //;s/ (.*//' | tail -n +2 | cut -c1-60 | tr '\n' ';' | cut -c1-200) | arm64: $(grep -E '^ *--- FAIL' $d/arm|head -4|tr '\n' ' ') $(tail -1 $d/arm)" >$d/res
rm -f $d/t
