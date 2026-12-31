# Making a release

A release is a tag `vX.Y.Z` on GitHub with three packages and their checksums. The tag needs all three numbers: Go puts it into the binary, for `gaston --version`, and ignores a tag like `v1.0`.

| package | gaston runs on |
|---|---|
| `linux-arm64` | arm64 Linux |
| `linux-x86_64` | x86-64 Linux |
| `macos-arm64` | macOS on Apple silicon |

All three make programs for arm64 Linux, and the same bytes. The one for macOS makes programs for the Mac as well, and those when a command names no target.

1. On a master that passed `go run ./cmd/checkall`, write the version into `release/VERSION`, commit and push. That commit is the release.
2. The push starts [the workflow "Packages"](../.github/workflows/packages.yml), which makes no tag. It runs `release/build.sh`, then `release/try.sh` with each package on arm64 Linux, x86-64 Linux and macOS on arm64, where its gaston compiles and links a few Linux programs, and then compares what the three made: it must be the same bytes. On arm64 Linux the programs are run too. On the Mac the package then makes programs for the Mac, a library and a plug-in among them, with no target named, and runs them. No machine here is a Mac, so this is the only trial of that package as a whole; the target for macOS has its own workflow, "macOS target".

       gh run watch

   `gh workflow run packages.yml --ref master -f version=v1.0.0` starts it for any version without a commit, with a token that may.
3. Take the packages that were tried:

       gh run download RUN -n packages -D build/release/v1.0.0

4. Make a draft, which only people with write access see. `--target` needs the full commit hash:

       gh release create v1.0.0 --draft --target COMMIT --title "gaston 1.0" --notes-file NOTES build/release/v1.0.0/*

5. Read it on GitHub, then publish. This makes the tag and the release public:

       gh release edit v1.0.0 --draft=false

By hand, on any host with Go: `release/build.sh v1.0.0 COMMIT` writes the packages to `build/release/v1.0.0/`, and `release/try.sh PACKAGE` tries one that runs on the host. On arm64 Linux, `TRY_EMULATOR=qemu-x86_64 release/try.sh` tries the x86-64 one.

The same commit, version of Go and script give identical packages.
`PACKAGE.md` is the README inside the packages.
