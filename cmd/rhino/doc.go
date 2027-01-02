// Command rhino validates repository hygiene from repo-config.yml.
//
// Package main is the process boundary: signals, streams, and exit codes. It is
// also the composition root, which wires the production adapters and holds the
// release identity.
package main
