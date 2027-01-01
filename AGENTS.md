# Repository guidance

- Read relevant existing files before editing.
- Preserve the toolchain in `go.mod`, the `pkg/` layout, and resource/error contracts.
- Preserve setup feature markers in marked files. <!-- [setup] -->
- Do not hand-reformat generated code under `pkg/db/sqlc/`. <!-- [postgres] -->
- Never add, write, run, propose, or plan tests unless explicitly requested. Formatting and static analysis are separate from tests; inspect `Makefile` targets before running aggregate commands.
- Keep log messages lowercase except proper nouns and use typed `slog` attributes with `*Context` methods whenever a context is in scope.
- **Documentation**: Keep engineering docs flat in `README.md`, `AGENTS.md`, and (when needed) flat `docs/<domain>.md` with one owner per topic. Update existing canonical docs in place (or add concise comments beside the code); never add nested `docs/` subdirectories, `plans/` archives, dated roadmaps, or sub-directory `README.md` files. Track cross-project work, backlog, and pending approvals in `~/Documents/agent-work/ROADMAP.md` and keep at most one living `ledger.md` per active `~/Documents/agent-work/<task>/` folder.
