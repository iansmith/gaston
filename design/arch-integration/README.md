# Material of the multi-architecture refactoring
- `critic.md`: the review of the plan. `skeptic/`: cases and fault scripts of the boundary reviews; the `.txt` keeps Go from building them.
- `mutants/`: 65 faults against the base, with the scripts and results. `approved/`: the only difference of the gate that is allowed.
- `gate-results.txt`: results of the gate up to 2026-12-27.
- `probe-conversion.patch`: a throwaway conversion, for reference.

The scripts have paths of the machine they ran on. The gate is `cmd/abicheck/gate.sh`; its frozen digests (27 MB) are not here, they are
made from the oracle commit 43c79206.
