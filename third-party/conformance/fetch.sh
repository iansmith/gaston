#!/bin/sh
# Fetch the pinned conformance corpora into third-party/conformance/corpus/
# (gitignored). Rerunning is a no-op for corpora already at the pinned commit.
#
# Usage: third-party/conformance/fetch.sh
# Requires: git with sparse-checkout and partial-clone support.
set -eu

DIR="$(cd "$(dirname "$0")" && pwd)/corpus"
mkdir -p "$DIR"

# fetch <name> <url> <commit> <subdir>...
# Blob-filtered, depth-1, sparse: only the <subdir>s are downloaded and checked
# out.
fetch() {
    name=$1 url=$2 commit=$3
    shift 3
    repo="$DIR/$name"
    # What the checkout must hold: the commit, and the directories when there is
    # more than one.
    want=$commit
    if [ $# -gt 1 ]; then want="$commit $*"; fi
    if [ -f "$repo/.fetched" ] && [ "$(cat "$repo/.fetched")" = "$want" ]; then
        echo "$name: already at $commit"
        return
    fi
    echo "$name: fetching $* at $commit ..."
    rm -rf "$repo"
    mkdir -p "$repo"
    git -C "$repo" init -q
    git -C "$repo" remote add origin "$url"
    patterns=
    for sub; do patterns="$patterns /$sub/"; done
    # The patterns have no spaces or wildcards.
    git -C "$repo" sparse-checkout set --no-cone $patterns
    git -C "$repo" fetch -q --depth 1 --filter=blob:none origin "$commit"
    git -C "$repo" -c advice.detachedHead=false checkout -q FETCH_HEAD
    echo "$want" > "$repo/.fetched"
}

fetch c-testsuite https://github.com/c-testsuite/c-testsuite.git \
    5c7275656d751de0e68b2d340a95b5681858ed07 tests/single-exec
# releases/gcc-13.3.0
fetch gcc https://github.com/gcc-mirror/gcc.git \
    b71f1de6e9cf7181a288c0f39f9b1ef6580cf5c8 \
    gcc/testsuite/gcc.c-torture/execute gcc/testsuite/gcc.c-torture/compile
fetch tinycc https://github.com/TinyCC/tinycc.git \
    812efdd02eca37ff7602602550f1752f367ef38e tests/tests2
