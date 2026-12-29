# AI disclosure

gaston is written by a person working with an AI.

## What the AI did

Claude, an AI made by Anthropic, wrote most of gaston: the compiler, the
assembler and the linker, the tests and the test harnesses, and the
documentation, including this page. It worked through Claude Code, which reads
and edits the repository and runs commands in it.

## What the person did

Ian Smith directs the work. He decides what gaston should do, what is in scope
and what is left out, and he accepts or rejects what Claude produces. Every
commit is made under his name. His decisions are recorded in the decision log
of [the plan for musl support](design/musl-support-plan.md).

He does not read every line; he reads the designs and the test results.

## How you can check this

The commit history shows it. From 3 April to 27 December 2026 there are 1,048
commits that are not merges, and 1,044 of them name Claude in a
`Co-Authored-By` line, with the model that did the work: Claude Opus (4.6 to
5.6), Claude Sonnet (4.6 to 5.6) and Claude Fable (5 and 5.2).

## What is not written by the AI

Third-party code is the work of its own authors, under their licenses: musl,
picolibc, the conformance suites, libc-test and the programs gaston is tested
on, whether the build fetches them or they are kept under `third-party/`.

## How the result is checked

Nothing is accepted because the AI wrote it. gaston is held to gcc: real
programs are built with both compilers and must print the same output, byte
for byte; the conformance suites, musl's own tests and randomly generated
programs are run the same way; and packages are built with their own build
systems and run their own tests. The results are recorded in the repository,
and a change that makes one worse does not pass.

These tests are good evidence, not proof. gaston can still compile a program
wrongly. If you find one, please open an issue.
