# Repository guidance

- Read relevant existing files before editing.
- Preserve the toolchain in `go.mod`, the `pkg/` layout, and resource/error contracts.
- Preserve setup feature markers in marked files. <!-- [setup] -->
- Do not hand-reformat generated code under `pkg/db/sqlc/`. <!-- [postgres] -->
- Never add, write, run, propose, or plan tests unless explicitly requested. Formatting and static analysis are separate from tests; inspect `Makefile` targets before running aggregate commands.
- Keep log messages lowercase except proper nouns and use typed `slog` attributes with `*Context` methods whenever a context is in scope.
