# Making a release

A release is a tag `vX.Y.Z` on GitHub with two packages and their checksums. The tag needs all three numbers: Go puts it into the binary, for `gaston --version`, and ignores a tag like `v1.0`.

1. Choose a commit of master that passed `go run ./cmd/checkall`.
2. Build the packages from it. This makes no tag:

       release/build.sh v1.0.0 COMMIT

3. Try both packages. The x86-64 one runs on an arm64 host with `qemu-x86_64`.
4. Make a draft, which only people with write access see. `--target` needs the full commit hash:

       gh release create v1.0.0 --draft --target COMMIT --title "gaston 1.0" --notes-file NOTES build/release/v1.0.0/*

5. Read it on GitHub, then publish. This makes the tag and the release public:

       gh release edit v1.0.0 --draft=false

The same commit, version of Go and script give identical packages.
`PACKAGE.md` is the README inside the packages.
