All commands must be run inside the Nix devshell. Use `nix develop` (or direnv) to enter it before running `bun`, `bunx`, etc.

No useless comments. A comment exists only to explain a non-obvious reason: an external constraint, a trap, an invariant
the code cannot express. Do not paraphrase the code, restate what a well-named function or field does, narrate changes or
history, or describe what the next line obviously does. This applies to doc comments too: write one only when the name and
signature do not already say it.
