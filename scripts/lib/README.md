# Script Libraries

The Go logic behind the thin entry points in [scripts/](../README.md). A shell script there prepares an environment or
passes arguments on; anything with branches, loops, or text parsing lives here. Each package's tests sit beside it.

## Directory Map

- [publicsafety/](publicsafety/) — the public-safety gate. The package holds every decision and reaches the host only
  through ports; [publicsafety/host/](publicsafety/host/) implements those ports with the file system, Git, `grep`, the
  scanner, and the tools that bootstrap it.
