#!/bin/bash
# old2.sh: the other mutants under hostcheck, and progtest if that sees nothing.
cd "$(dirname "$0")"
export PATH=$PATH:/usr/local/go/bin
tree=/home/ubuntu/.t3/worktrees/gaston/arch-mutants heavy=../../heavy bin=$(realpath ../frozen/bin) here=$PWD
heavy=$(realpath $heavy)
exec 21>>lock; flock 21
cd $tree || exit 2
for g in "$@"; do
	git checkout -q -- .
	for n in ${g//,/ }; do patch -s -p1 --no-backup-if-mismatch <$here/$n.patch || exit 2; done
	r=
	for c in hostcheck progtest; do
		[ $c = hostcheck ] && o=-o || o=-objects
		if $heavy $bin/$c -j 4 $o build/m.txt >build/m.log 2>&1; then
			k=$(diff build/mbase/$c.txt build/m.txt | grep -c '^<'); diff build/mbase/$c.txt build/m.txt >$here/results/old2.$c.${g%%,*}
		else k="fails: $(tail -n 1 build/m.log | cut -c1-120)"; fi
		r="$r $c $k;"
		[ "$k" = 0 ] || break
	done
	echo "$g:$r" | tee -a $here/old2.txt
done
git checkout -q -- .
