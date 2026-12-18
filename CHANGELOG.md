# Changelog

## [Unreleased]

### Added
- `ado deps <id | !prId>` prints, as a tree rooted at the item or PR, everything upstream that blocks it, walked to the end: predecessors, children, linked PRs and spec wiki pages; for a PR, the predecessors of its work items. `--open` hides finished blockers and what is behind them; `--json` gives each node its depth and the keys it blocks. Same rules as the dependency tab of `ado web`, without the downstream half.
- The dependency tab of `ado web` holds several trees in browser-style tabs, each with its own back history: ＋ opens one, × or a middle click closes it, drag reorders, double-click renames it (an empty name goes back to the root's number and title). An item number clicked on another tab switches to the tab already showing it, or opens a new one; ⌘ / Ctrl-click or a middle click on ◎ opens that root in a new tab. Tabs and names survive a reload.
- `ado web` has a **相依關係** (dependency tree) tab (#8): everything that blocks a work item or pull request, and everything it blocks, directly or not. Predecessor links, children, linked pull requests and linked wiki pages count as blockers. Colored by state, details on hover, click opens the item, ◎ makes it the root, and clicking an item number (`#123` / `!123`) on any other tab opens its tree; it refreshes itself every 60 seconds, or at once with ↻ 立即更新.
- `ado pr --comment` tags people: `@<Display.Name>` in `-d` becomes an Azure DevOps mention, which notifies them. Nothing is posted when no user, or more than one, has exactly that name.
- `ado web` has a **Pull Requests** tab: active PRs waiting for my review (required first), created by me, and those I already voted on or that are drafts, with review status, each reviewer's vote, merge conflicts and age. Read-only.
- `ado web` has a **燃盡圖** (burndown) tab: pick a sprint and see, day by day, my remaining hours (Task / Bug / Issue) or open items in it against an ideal line that only drops on working days. Each day is replayed from the items' revision history, so items added, moved out or reassigned mid-sprint count only on the days they were mine in that sprint.
- `ado update <id> --predecessor <id,...>` links the items that must finish first (Dependency-Reverse); an existing link is not added again.
- `ado web` serves a local dashboard on 127.0.0.1 (`--port`, `--days`, `--no-open`): my progress, a gantt chart, the not-Closed descendants of each of my epics, and inline edits of state and remaining work.
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
- `ado pr --vote <id> --as approve|suggest|wait|reject|reset` casts your vote on a PR (keeps your required/optional status); `-d` posts a comment thread first. Works from any directory.
- `ado search [term...]` finds work items across the whole project by title or tag, with `-t/--type`, `-s/--state`, `--tag`, `--mine`, `--since`, `--top` and `--json`; output matches `ado query`.
- `ado new -t feature` creates Feature work items (also in the TUI create form).
- `ado update` sets the parent (`--parent`, replacing an existing one; `0` unlinks), assignee (`--assign`), `--area`, `--iteration`, and adds discussion comments (`--comment`).
- `ado pr --comment <id> -d "<markdown>"` posts one active comment thread on a PR, looked up by ID across the project (works from any directory).
- **Multiple named queries** — new `queries:` list (`name` + `id`) in `~/.ado/config.yaml`. The Query TUI shows a tab bar of query names; `tab`/`shift+tab` (or `]`/`[`) cycles and `s` opens a picker. Loaded results are cached per query (`r` refreshes); late responses for a query you've switched away from are discarded.
- Settings → ADO → **Queries** sub-list replaces the single "Query ID" field: add / edit / delete (2×) / set default (`space`) / reorder (`K`/`J`).
- `ado query -i` and `ado tui -i` accept a query **name** as well as an ID.
- Query TUI is **paged**: only the rows that fit the terminal are drawn, with a `Page x/y · rows a–b of n` line; `←`/`→` (or `h`/`l`) jump a page, `pgup`/`pgdn`/`g`/`G` also work.

### Changed
- Query TUI columns now have sensible widths: Tags / Assigned To are capped at 20, Type at 12, State at 10, and Title takes the remaining terminal width. Longer cells are truncated with `…` (full value still shown when editing and still matched by `/` filter).

### Fixed
- `ado pr show 7308` no longer creates a PR titled "show": a title that is a single read-action word (`show`, `list`, `view`, `get`, `status`, `ls`) is refused before any push or API call, with a hint such as `did you mean: ado pr --show 7308?`. Multi-word titles are unaffected.
- `ado new` no longer gives a user story, feature, epic, bug or issue 6 h of estimate and remaining work: without `--est`, only a task gets the default 6 h.
- `ado pr` can open and list PRs in a project wiki: repositories are listed with `includeHidden=true`, since wikis are hidden repos.

### Migration
- None required. `query_id` remains the default query; if it isn't in `queries:` it appears as "Default" and is persisted into the list the next time Settings saves.

## [v0.1.0] - 2026-06-07

### Added
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
Bring the `ado` CLI up to parity with the TUI for work-item mutation and PR browsing:

- **`ado update <id>`** — change a work item's `--title`, `--state`, `--tags`, `--est`, `--remaining` in a single PATCH. Only the flags you pass are touched, mirroring the inline-editable columns in the query TUI. New `UpdateWorkItemFields` API.
- **`ado move <id> [id...]`** — move one or more work items to an iteration. `--iteration <name|path>` matches by path, then name (case-insensitive exact, then substring); `--current` targets the team's current sprint.
- **`ado rm <id> [id...]`** (alias `delete`) — send work items to the recycle bin, with a confirmation prompt (`--yes`/`-y` to skip).
- **`ado pr` listing categories** — `--created`, `--assigned` (any reviewer), `--required` (default), and `--repo <name>` (active PRs in a repo). Matches the four categories in the PR TUI.

## [v0.0.9] - 2026-06-04

### Added
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
- Query TUI: batch delete selected work items (`D`) — sends them to the recycle bin after a `y`/`n` confirmation, mirroring the multi-select (Space) → move (`m`) flow. New `DeleteWorkItem` API.

## [v0.0.8] - 2026-06-04

### Changed
- **Multi-author commit collection**: `summary.author` (single git author) is replaced by `summary.authors` — a list of author patterns that are OR'd together — so commits made under multiple git identities (e.g. work vs. personal name/email) are all collected. Fixes commits being silently dropped when the configured pattern didn't match every identity.
- `ado commits -a` now accepts a comma-separated list of author filters; the TUI settings "Authors" field accepts the same.

### Migration
- In `~/.ado/config.yaml`, replace `author: <name>` with a list:
  ```yaml
  summary:
    authors:
      - <pattern1>
      - <pattern2>
  ```
  Each pattern is matched by git (case-sensitive regex) against the full `Name <email>` string; email substrings make the most stable patterns.

## [v0.0.7] - 2026-04-29

### Fixed
- `ADO_ORG` / `org` config now accepts plain org name (e.g. `Advantech-EBO`) instead of requiring full URL; full URL still supported for backward compatibility

## [v0.0.6] - 2026-04-23

### Added
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
- `ado model` command: manage LLM profiles (`add`/`ls`/`select`/`rm`/`current`); profiles stored under `~/.ado/models/`
- Gemini provider support in LLM layer (alongside Claude/OpenAI/Ollama)
- TUI profile wizard for creating model profiles from settings screen
- Query TUI: multi-select rows (Space / `a` to toggle all visible) and batch move to iteration (`m`)
- `ado commits` command — preview the commits that `ado summary` would feed to the LLM
- LICENSE (GPL-3.0) and project banner image

### Changed
- `resolveTeam()` helper extracted in `internal/api/query.go`; new `ListIterations()` API
- Filepicker and settings TUI refinements
- Removed stale `ADO_TEAM` guidance and `.ado_cache.json` from repo

## [v0.0.5] - 2026-04-16

### Added
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
- `/` filter in query TUI — live substring match across all cells, with count shown in title
- Query rows sorted by ID on load
- Per-row State coloring (active/new/closed/resolved/removed)

### Changed
- Query view now uses the custom renderer for all modes, so State colors render correctly without breaking column alignment

## [v0.0.4] - 2026-04-15

### Added
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
- Parent link support in `ado new` — `--parent/-p <id>` flag and new Parent step in TUI create wizard
- File-based logging across mediator, HTTP client, and TUI entry points (`internal/logging/logger.go`)

## [v0.0.3] - 2026-04-14

### Added
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
- Pipeline monitor feature in TUI (`internal/tui/pipeline.go`)
- Summary report save-to-file flow with editable path in TUI
- Press Enter on saved screen to open the report folder in OS file manager
- File picker component for selecting template/output paths (`internal/tui/filepicker.go`)
- LLM `Complete` signature now accepts a system prompt; Claude uses top-level `system` field, OpenAI prepends a `role:"system"` message
- Summary template split into system prompt (format rules) + user message (commits/work items data) so the LLM actually follows the template
- `Using template: <source>` log line to make template fallback behavior visible
- Extended settings screen with summary/LLM sections

### Changed
- Unified config into single `~/.ado/config.yaml` (replaces separate `.env` + template/output files)
- `default_template.md` rewritten as pure format instructions with required section structure and Traditional Chinese output

## [v0.0.2] - 2026-04-08

### Added
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
- Makefile with `build`, `install`, `cross`, `snapshot`, `release`, `clean` targets
- goreleaser configuration for multi-platform releases (linux/darwin/windows × amd64/arm64)
- Prerequisites and Quick Start sections in README

### Changed
- README restructured with bilingual quick start guide

## [v0.0.1] - 2026-04-07

### Added
- `ado pr --update <id> -r <reviewer> -o <reviewer>` adds required / optional reviewers to an existing PR (before, `-r` and `-o` were silently ignored with `--update`); alone it does not touch title or description.
- Azure DevOps CLI with CQRS + MediatR architecture
- `ado query` — list work items from saved queries
- `ado new` — create work items (task, bug, epic, issue, user story)
- `ado pr` — list and create pull requests with auto-complete support
- `ado tui` — interactive TUI with Bubble Tea
- TUI: inline cell editing, state picker, scrollable lists
- TUI: PR category menu (created by me, assigned to me, by repo)
- TUI: work item creation wizard with tag caching and iteration support
- TUI: settings screen for editing .env values
- Auto-push local branch to remote before creating PR
- Local cache for tags, favorite repos, and reviewer names
