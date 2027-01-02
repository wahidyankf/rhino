# repository

The shared kernel of the inspected tree. Every context may import it, and it imports no context. It is filling while the
module moves to bounded contexts.

- [`domain/`](domain/README.md) holds the pure vocabulary of the tree.
- [`application/`](application/README.md) declares the ports over the tree.
- [`adapters/`](adapters/README.md) holds the kernel's host adapters.
