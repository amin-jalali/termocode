package app

// Docs — the user documentation site and the pure, side-effect-free
// catalogs that cmd/docgen turns into docs/reference/*.md. Nothing here
// starts nvim or a UI. When you add a key, palette command, setting or
// config file, update the matching list and run `go run ./cmd/docgen`.

import (
	"sort"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/amin-jalali/termocode/internal/ai"
	"github.com/amin-jalali/termocode/internal/keymap"
	"github.com/amin-jalali/termocode/internal/picker"
	"github.com/amin-jalali/termocode/internal/rtl"
	"github.com/amin-jalali/termocode/internal/toast"
)

// DocsURL is the user documentation site.
const DocsURL = "https://amin-jalali.github.io/termocode/"

// docsHost is DocsURL without scheme and trailing slash, for short hints.
const docsHost = "amin-jalali.github.io/termocode"

// openDocs opens DocsURL in the system browser ("Help: Open
// Documentation"). If no browser can be started, the URL is shown in a
// toast so the user can copy it.
func (m *Model) openDocs() tea.Cmd {
	var c tea.Cmd
	if err := osOpen(DocsURL); err != nil {
		m.toast, c = m.toast.PushDetail(toast.Warn, "Open the docs in your browser", DocsURL)
		return c
	}
	m.toast, c = m.toast.PushDetail(toast.Info, "Opened", DocsURL)
	return c
}

// ── Palette ─────────────────────────────────────────────────────────────

// PaletteEntry is one static command palette row.
type PaletteEntry struct {
	ID    string
	Title string
	// Hint is the text shown on the right of the palette row.
	Hint string
	// Keys are the default keymap keys (Bubble Tea strings) of the
	// command's action, sorted. Empty when the command has no key.
	Keys []string
}

// paletteActions maps a palette ID to the keymap Action that does the same
// thing, so the reference can show the real default key next to the
// command (the palette Hint is free text and can drift).
var paletteActions = map[string]keymap.Action{
	"save":                        keymap.ActionSave,
	"save-all":                    keymap.ActionSaveAll,
	"close-buffer":                keymap.ActionCloseBuffer,
	"reopen-closed":               keymap.ActionReopenClosed,
	"clipboard-history":           keymap.ActionClipboardHistory,
	"next-buffer":                 keymap.ActionNextBuffer,
	"prev-buffer":                 keymap.ActionPrevBuffer,
	"toggle-explorer":             keymap.ActionToggleExplorer,
	"toggle-actions-panel":        keymap.ActionToggleActionsPanel,
	"focus-explorer":              keymap.ActionFocusExplorer,
	"focus-editor":                keymap.ActionFocusEditor,
	"reveal-file":                 keymap.ActionRevealFile,
	"toggle-terminal":             keymap.ActionToggleTerminal,
	"open-shell":                  keymap.ActionOpenShell,
	"terminal-new-tab":            keymap.ActionTerminalNewTab,
	"terminal-close-tab":          keymap.ActionTerminalCloseTab,
	"terminal-next-tab":           keymap.ActionTerminalNextTab,
	"terminal-prev-tab":           keymap.ActionTerminalPrevTab,
	"terminal-split-right":        keymap.ActionTerminalSplitRight,
	"terminal-split-down":         keymap.ActionTerminalSplitDown,
	"terminal-focus-prev-pane":    keymap.ActionTerminalFocusPrevPane,
	"terminal-focus-next-pane":    keymap.ActionTerminalFocusNextPane,
	"quick-open":                  keymap.ActionQuickOpen,
	"duplicate-line":              keymap.ActionDuplicateLine,
	"toggle-comment":              keymap.ActionToggleComment,
	"preview-md":                  keymap.ActionMarkdownPreview,
	"find-files":                  keymap.ActionWorkspaceSearch,
	"search-next-result":          keymap.ActionNextSearchResult,
	"search-prev-result":          keymap.ActionPrevSearchResult,
	"replace-in-file":             keymap.ActionReplaceInFile,
	"toggle-inlay-hints":          keymap.ActionToggleInlayHints,
	"pick-theme":                  keymap.ActionPickTheme,
	"git-stage-hunk":              keymap.ActionStageHunk,
	"git-unstage-hunk":            keymap.ActionUnstageHunk,
	"git-discard-hunk":            keymap.ActionDiscardHunk,
	"git-stage-lines":             keymap.ActionStageLines,
	"git-unstage-lines":           keymap.ActionUnstageLines,
	"code-actions":                keymap.ActionCodeActions,
	"code-action-apply-preferred": keymap.ActionApplyPreferredCodeAction,
	"goto-symbol-file":            keymap.ActionGotoSymbolInFile,
	"bookmark-toggle":             keymap.ActionToggleBookmark,
	"bookmark-list":               keymap.ActionShowBookmarks,
	"goto-line":                   keymap.ActionGotoLine,
	"split-vertical":              keymap.ActionSplitVertical,
	"split-horizontal":            keymap.ActionSplitHorizontal,
	"close-split":                 keymap.ActionCloseSplit,
	"format-document":             keymap.ActionFormatDocument,
	"open-recent":                 keymap.ActionOpenRecent,
	"toggle-wrap":                 keymap.ActionToggleWordWrap,
	"alternate-file":              keymap.ActionAlternateFile,
	"next-diagnostic":             keymap.ActionNextDiagnostic,
	"prev-diagnostic":             keymap.ActionPrevDiagnostic,
	"toggle-hidden":               keymap.ActionToggleHidden,
	"cheat-sheet":                 keymap.ActionShowCheatSheet,
	"help-context":                keymap.ActionContextHelp,
	"buffer-info":                 keymap.ActionShowBufferInfo,
	"hover":                       keymap.ActionHover,
	"find-references":             keymap.ActionFindReferences,
	"replace-workspace":           keymap.ActionReplaceInWorkspace,
	"goto-type-def":               keymap.ActionGotoTypeDef,
	"goto-impl":                   keymap.ActionGotoImplementation,
	"run-tests":                   keymap.ActionRunTests,
	"testing-run-all":             keymap.ActionRunTests,
	"git-blame":                   keymap.ActionGitBlameLine,
	"git-history":                 keymap.ActionFileHistory,
	"zen-mode":                    keymap.ActionToggleZenMode,
	"reload-window":               keymap.ActionReloadWindow,
	"detach-session":              keymap.ActionDetachSession,
	"services-focus":              keymap.ActionServicesFocus,
	"db-focus":                    keymap.ActionDatabasesFocus,
	"http-send":                   keymap.ActionHTTPSend,
	"toggle-auto-save":            keymap.ActionToggleAutoSave,
	"next-hunk":                   keymap.ActionNextHunk,
	"prev-hunk":                   keymap.ActionPrevHunk,
	"reload-buffer":               keymap.ActionReloadBuffer,
	"open-url":                    keymap.ActionOpenURL,
	"pin-tab":                     keymap.ActionPinTab,
	"copy-file-ref":               keymap.ActionCopyFileRef,
	"snippet-picker":              keymap.ActionShowSnippetPicker,
	"debug-start":                 keymap.ActionDebugStartContinue,
	"debug-stop":                  keymap.ActionDebugStop,
	"debug-toggle-breakpoint":     keymap.ActionDebugToggleBreakpoint,
	"debug-step-over":             keymap.ActionDebugStepOver,
	"debug-step-into":             keymap.ActionDebugStepInto,
	"debug-step-out":              keymap.ActionDebugStepOut,
	"tasks-run":                   keymap.ActionRunTask,
	"tasks-rerun":                 keymap.ActionRerunTask,
	"problems-panel":              keymap.ActionShowProblems,
	"ai-open-chat":                keymap.ActionToggleActionsPanel,
	"ai-trigger-inline":           keymap.ActionAITriggerInline,
	"ai-edit":                     keymap.ActionAIEditSelection,
	"ai-toggle-inline":            keymap.ActionAIToggleInline,
	"ai-profile-next":             keymap.ActionAINextProfile,
	"ai-agents":                   keymap.ActionAIToggleAgents,
	"itermoc-open":                keymap.ActionItermocToggle,
	"git-ci-fix":                  keymap.ActionGitCIFix,
	"layout-open":                 keymap.ActionLayoutOpen,
	"web-stop":                    keymap.ActionWebStop,
	"worktree-view":               keymap.ActionWorktreeView,
	"worktree-jump":               keymap.ActionWorktreeJump,
	"quit":                        keymap.ActionQuit,
}

// PaletteCatalog returns every static command palette row (the same rows
// the palette shows, minus user commands from commands.json and "Ext:"
// commands from extensions, which only exist at run time), with the
// default keys of each row's action.
func PaletteCatalog() []PaletteEntry {
	km := keymap.Default()
	items := withKeyHints(append(paletteItems(), tasksPaletteItems()...), km)
	out := make([]PaletteEntry, 0, len(items))
	for _, it := range items {
		e := PaletteEntry{ID: it.ID, Title: it.Title, Hint: it.Hint}
		if a, ok := paletteActions[it.ID]; ok {
			e.Keys = km.KeysFor(a)
		}
		out = append(out, e)
	}
	return out
}

// maxHintKeys caps how many keys a palette hint lists, so the row stays short.
const maxHintKeys = 2

// withKeyHints sets the Hint of every palette item that runs a keymap
// Action (paletteActions) from the keys bound to it in km, so hints follow
// the real keymap — including keymap.json overrides — and cannot drift.
// Keys named in the static Hint come first, in that order (the static
// hint says which key is the main one); other bound keys follow. An item
// whose action has no key keeps its static Hint: that is a Neovim-side
// key (for example Shift+Alt+Down), checked by TestPaletteHintsMatchKeymap.
func withKeyHints(items []picker.Item, km keymap.KeyMap) []picker.Item {
	out := make([]picker.Item, len(items))
	copy(out, items)
	for i, it := range out {
		a, ok := paletteActions[it.ID]
		if !ok {
			continue
		}
		if h := keyHint(km.KeysFor(a), it.Hint); h != "" {
			out[i].Hint = h
		}
	}
	return out
}

// keyHint builds a hint from bound key strings: unique human names
// ("alt+T" and "alt+shift+t" are both Alt+Shift+T), keys mentioned in
// static first, then the rest sorted, at most maxHintKeys of them.
func keyHint(keys []string, static string) string {
	var names []string
	seen := map[string]bool{}
	for _, k := range keys {
		h := keymap.HumanKey(k)
		if !seen[h] {
			seen[h] = true
			names = append(names, h)
		}
	}
	if len(names) == 0 {
		return ""
	}
	pos := func(n string) int {
		for i, p := range strings.Split(static, " / ") {
			if strings.EqualFold(strings.TrimSpace(p), n) {
				return i
			}
		}
		return len(static) + 1
	}
	sort.SliceStable(names, func(i, j int) bool {
		pi, pj := pos(names[i]), pos(names[j])
		if pi != pj {
			return pi < pj
		}
		return names[i] < names[j]
	})
	if len(names) > maxHintKeys {
		names = names[:maxHintKeys]
	}
	return strings.Join(names, " / ")
}

// PaletteActionFor returns the keymap Action a palette ID runs, if any.
func PaletteActionFor(id string) (keymap.Action, bool) {
	a, ok := paletteActions[id]
	return a, ok
}

// ── Settings ────────────────────────────────────────────────────────────

// SettingEntry is one config.json key.
type SettingEntry struct {
	ID          string // Settings row id ("setting-theme"); "" for file-only keys
	Key         string
	Type        string
	Default     string
	Description string
	// Category is the Settings modal group ("Appearance", "Editor", …).
	// Keys that only exist in the file use "<group> (file only)".
	Category string
	// Choices are the values of an enum setting.
	Choices []string
}

// fileOnlySettings are config.json keys with no row in the Settings modal.
// They are set by other UI (named in the description) or by hand.
var fileOnlySettings = []SettingEntry{
	{Key: "git_status_blame", Type: "bool", Default: "false", Category: "Git (file only)", Description: "The status bar shows who last changed the cursor line, and when. Click it to open the commit. Toggle with Git: Toggle Blame in Status Bar."},
	{Key: "git_inline_blame", Type: "bool", Default: "false", Category: "Git (file only)", Description: "Author, age and subject of the cursor line's commit at the end of the line. Toggle with Git: Toggle Inline Blame."},
	{Key: "git_line_lens", Type: "bool", Default: "false", Category: "Git (file only)", Description: "A dim line above the cursor's block (the run of non-blank lines) names who changed it last, when, the commit, and how many authors and commits made it. Toggle with Git: Toggle Line History Lens; Git: Show History of Block lists the block's commits."},
	{Key: "git_blame_ignore_whitespace", Type: "bool", Default: "false", Category: "Git (file only)", Description: "Blame ignores whitespace-only changes (git blame -w). Set with Git: Blame Options…."},
	{Key: "git_blame_detect_moves", Type: "bool", Default: "false", Category: "Git (file only)", Description: "Blame keeps the first commit of lines that were moved or copied (git blame -M -C). Set with Git: Blame Options…."},
	{Key: "db_max_rows", Type: "int", Default: "10000", Category: "Databases (file only)", Description: "Maximum loaded rows per SQL result (1–100000). Larger results are cut and marked."},
	{Key: "db_page_rows", Type: "int", Default: "100", Category: "Databases (file only)", Description: "Rows per SQL result page (1–1000)."},
	{Key: "db_timeout", Type: "int", Default: "30", Category: "Databases (file only)", Description: "Maximum seconds for a console statement. The session also enforces its own timeout."},
	{Key: "db_history_max", Type: "int", Default: "500", Category: "Databases (file only)", Description: "Maximum SQL history entries kept in db/history.jsonl."},
	{Key: "db_ai_max_kb", Type: "int", Default: "32", Category: "Databases (file only)", Description: "Maximum size in KB of one AI database tool answer (1–1024). Longer results are cut and marked."},
	{Key: "db_redis_separator", Type: "string", Default: ":", Category: "Databases (file only)", Description: "Separator that groups Redis keys into namespaces in the tree (session:ab12 is under session:). Empty: no grouping."},
	{Key: "db_redis_max_keys", Type: "int", Default: "10000", Category: "Databases (file only)", Description: "Most Redis keys one tree row loads with SCAN (100–1000000). Past it the row says so; open a namespace to see more."},
	{Key: "db_number_format", Type: "string", Default: "(none)", Category: "Databases (file only)", Description: "Pattern for number cells in the result grid, like #,##0.00: a comma groups thousands, after the dot 0 is a digit always shown and # a digit shown when not zero. Empty: as the server sends it."},
	{Key: "db_date_format", Type: "string", Default: "(none)", Category: "Databases (file only)", Description: "Pattern for DATE columns, like dd/MM/yyyy (yyyy yy MMM MM dd EEE; text in 'quotes'). Empty: yyyy-MM-dd."},
	{Key: "db_time_format", Type: "string", Default: "(none)", Category: "Databases (file only)", Description: "Pattern for timestamps, like yyyy-MM-dd HH:mm:ss.SSS XXX (also hh a for 12 hours, z for the zone name). Empty: RFC 3339."},
	{Key: "db_time_zone", Type: "string", Default: "(none)", Category: "Databases (file only)", Description: "Zone the grid shows timestamps in: local, UTC or a name like Europe/Berlin. Empty: the zone of each value."},
	{Key: "db_bool_style", Type: "enum", Default: "true/false", Category: "Databases (file only)", Choices: []string{"true/false", "yes/no", "1/0", "check"}, Description: "How the grid shows boolean cells."},
	{Key: "db_alternate_rows", Type: "bool", Default: "false", Category: "Databases (file only)", Description: "Shade every second row of the result grid."},
	{Key: "db_lob_bytes", Type: "int", Default: "65536", Category: "Databases (file only)", Description: "Most bytes of one long text or binary cell the grid shows; the rest is cut and the full size is shown. 0: no limit. Copy and export keep the whole value."},
	{Key: "db_geometry_format", Type: "enum", Default: "hex", Category: "Databases (file only)", Choices: []string{"hex", "wkt"}, Description: "How the grid shows geometry columns: hex bytes, or WKT text like SRID=4326;POINT(1 2) (WKB, EWKB and MySQL values)."},
	{Key: "db_exec_mode", Type: "enum", Default: "largest", Category: "Databases (file only)", Choices: []string{"largest", "smallest", "from-caret", "ask"}, Description: "What the Run key sends from a .sql file: the whole statement at the caret, the smallest one (a subquery too), it and all after it, or a list to choose from. Set with Databases: Choose Execution Mode…."},
	{Key: "db_selection_split", Type: "bool", Default: "true", Category: "Databases (file only)", Description: "Split a selection into statements (true) or send it to the server as one text (false)."},
	{Key: "db_result_new_tab", Type: "bool", Default: "false", Category: "Databases (file only)", Description: "Each run opens a new result tab and keeps the old ones (up to 9) instead of replacing the tabs that are not pinned."},
	{Key: "db_auto_transpose", Type: "bool", Default: "false", Category: "Databases (file only)", Description: "A console result with one row opens flipped: one line per column (t flips it back)."},
	{Key: "db_row_numbers", Type: "bool", Default: "false", Category: "Databases (file only)", Description: "The result grid shows the row number in front of each row (I on the page turns it on or off)."},
	{Key: "db_column_types", Type: "bool", Default: "false", Category: "Databases (file only)", Description: "The result grid shows each column's type after its name (T on the page turns it on or off)."},
	{Key: "db_inline_result", Type: "bool", Default: "false", Category: "Databases (file only)", Description: "After a console run, the first rows of the result show under the statement in the .sql file (Databases: Clear Inline Results removes them)."},
	{Key: "db_introspect_level", Type: "enum", Default: "auto", Category: "Databases (file only)", Choices: []string{"auto", "names", "objects", "full"}, Description: "How much a table row in the tree loads: names only, columns, or columns with indexes and foreign keys. auto loads less in schemas with many objects."},
	{Key: "db_complete_catalogs", Type: "bool", Default: "false", Category: "Databases (file only)", Description: "SQL completion also offers the system catalogs (pg_catalog, information_schema, sqlite_master…)."},
	{Key: "db_csv_separator", Type: "string", Default: ",", Category: "Databases (file only)", Description: "Separator of CSV exports: one character, or \\t for a tab."},
	{Key: "db_csv_header", Type: "bool", Default: "true", Category: "Databases (file only)", Description: "CSV and TSV exports start with a row of column names."},
	{Key: "db_csv_null", Type: "string", Default: "(empty)", Category: "Databases (file only)", Description: "Text a NULL cell gets in CSV and TSV exports."},
	{Key: "db_export_mask", Type: "string[]", Default: "[]", Category: "Databases (file only)", Description: "Column names (any case; * and ? match) whose values exports, Copy As and Export Tables to Folder write as ••••, for example [\"*password*\", \"email\"]."},
	{Key: "db_sql_syntax_off", Type: "string[]", Default: "[]", Category: "Databases (file only)", Description: "SQL dialects whose syntax errors the live inspections do not show, for example [\"mysql\"]. Unknown names and other warnings stay."},
	{Key: "containers_engine", Type: "enum", Default: "auto", Category: "Containers (file only)", Choices: []string{"auto", "docker", "podman"},
		Description: "Container engine of the Containers view. auto tries Docker, then Podman; docker or podman uses only that engine. Press R in the view after changing it."},
	{Key: "containers_sections", Type: "string[]", Default: "all", Category: "Containers (file only)",
		Description: "Sections shown by the Containers view, across workspaces. The Containers menu writes this list; collapse state is kept in the workspace session."},
	{Key: "ai_inline_model", Type: "string", Default: "(provider default)", Category: "AI (file only)",
		Description: "Model for inline ghost-text completions. Empty uses a fast model of the provider (for example Claude Haiku or gpt-4.1-mini)."},
	{Key: "ai_auto_approve", Type: "string[]", Default: "[]", Category: "AI (file only)",
		Description: "Agent tool classes that run without asking: " + strings.Join(ai.ToolClasses, ", ") + ". Set with AI: Agent Auto-Approve…."},
	{Key: "ai_edit_review", Type: "enum", Default: "review", Category: "AI (file only)", Choices: []string{"review", "auto"},
		Description: "review: the agent's file changes (write_file, create_file, LSP rename, code actions, format) open as a diff where you accept or reject each change; the agent waits and is told what was written. auto: the old way (a confirm dialog, or no question when fileWrite is auto-approved). Auto-approving fileWrite also skips the review. Toggle with AI: Toggle Edit Review."},
	{Key: "ai_review_order", Type: "enum", Default: "explain", Category: "AI (file only)", Choices: []string{"explain", "proposed"},
		Description: "Order of the files in the AI review card (and the web's review cards). explain: the files that explain the change come first: notes and docs, then schemas and the files that define new names, then the code that uses them, tests last; each moved file says why. proposed: the order the agent proposed them in. Toggle with AI: Toggle Review Order."},
	{Key: "ai_max_steps", Type: "int", Default: strconv.Itoa(ai.DefaultMaxSteps), Category: "AI (file only)",
		Description: "Most tool steps the AI agent takes for one chat message. At the limit the turn pauses; with keep going on (ai_keep_going) it goes on by itself, else it asks you to send \"continue\"."},
	{Key: "ai_repeat_call_limit", Type: "int", Default: strconv.Itoa(ai.DefaultRepeatLimit), Category: "AI (file only)",
		Description: "The AI agent's loop brake: the same tool call (same tool, same arguments) this many times in a row is not run; the AI is told to try another way, and the chat shows \"Same call N times in a row: not run\". If it makes the same call once more, the turn stops with a note. A negative value turns it off."},
	{Key: "ai_prices", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Model prices in US dollars per million tokens, by model id prefix, over the built-in table (checked " + ai.PricesDate + "): for example `{\"my-model\": {\"in\": 3, \"out\": 15, \"cache_read\": 0.3, \"cache_write\": 3.75}}`. A missing cache price is the input price. Your entry wins over a built-in one. Ollama and LM Studio cost $0; a model with no price shows tokens only."},
	{Key: "ai_context_windows", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Context window in tokens, by model id prefix, over the built-in table: for example `{\"qwen2.5-coder\": 32768}`. Used for the context % of a turn; a model with no window shows none."},
	{Key: "ai_tool_groups", Type: "enum", Default: "on", Category: "AI (file only)", Choices: []string{ai.ToolGroupsOn, ai.ToolGroupsOff},
		Description: "on: a chat request sends only the core tools (files, search, run_command, git status and diff, tests, todos, agent runs, skills) and tool_search; the AI loads the other tools by group (db, containers, git, ide …) when it needs them, and a loaded group stays for the chat. A database attachment loads the db group at once. Requests are much smaller and faster. off: every tool on every request."},
	{Key: "ai_abilities", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "State of each AI tool group (db, containers, kube, files, …), for example `{\"kube\": \"off\", \"db\": \"on\"}`. on: the group's tools are in every request. demand (the default): the AI loads them with tool_search when it needs them. off: never sent; when a task needs the group, the AI asks with a card (ability_request) and you decide. A group you did not set is on demand, except db, containers and kube: they are off while termocode finds nothing for them (no saved connection or project file, no compose file or Dockerfile, no kubeconfig). Set with AI: Abilities…."},
	{Key: "ai_prompt_cache", Type: "enum", Default: "5m", Category: "AI (file only)", Choices: ai.PromptCacheModes,
		Description: "Prompt cache of Claude (Anthropic key or Claude sign-in). 5m: the tools, the system prompt and the chat so far are cached for 5 minutes, so each next step reads them at a small part of the input price. 1h: the cache lasts an hour (writing it costs more; good when you pause between messages). off: nothing is cached."},
	{Key: "ai_reasoning", Type: "enum", Default: "(model default)", Category: "AI (file only)", Choices: ai.ReasoningLevels,
		Description: "Reasoning level of each new chat and of the main model slot: low, medium, high, xhigh or max (more thinking: better answers on hard problems, slower, more tokens). Empty: the model's default. A slot sets its own with ai_models.<slot>.reasoning. \"think\" / \"ultrathink\" in a message raise one turn to high / max; AI: Next Reasoning Level changes it for one chat."},
	{Key: "ai_fallback", Type: "string[]", Default: "[]", Category: "AI (file only)",
		Description: "Backup models of the main slot, in order: slot names or <provider>/<model>, for example `[\"gpt\", \"openrouter/anthropic/claude-sonnet-5-5\"]` (at most " + strconv.Itoa(ai.MaxFallbacks) + "). When a request fails before any text — a busy server after 3 retries, a rate, usage or credit limit, a refused key or an expired sign-in — the turn moves to the next one and the chat shows a line \"Now using …\". A slot sets its own list with ai_models.<slot>.fallback. A backup with no key is skipped."},
	{Key: "ai_router", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Auto model pick of plain chat turns (Default profile only): `{\"mode\": \"auto\", \"quick\": \"quick\", \"deep\": \"main\", \"rules\": [{\"words\": [\"docs\", \"readme\"], \"slot\": \"writer\"}]}`. mode auto (AI: Toggle Auto Model Pick, after a card) or off (the default). Rules come first, in order: a message that holds one of the words (whole words, any case) runs on that slot (at most " + strconv.Itoa(ai.MaxRouteRules) + " rules). Else a local guess, with no extra request: a short, simple message runs on quick; code, an attached file or image, a long message, think, or words like refactor, design, debug or why run on deep. The chat shows a line \"Auto model: <slot> — <why>\" for you only. A slot that can not run leaves the turn on main. Other profiles and agent runs keep their models."},
	{Key: "ai_concurrency", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Most AI requests that run at the same time, per provider or per model: for example `{\"anthropic\": 2, \"openai/gpt-5\": 1}` (1 to " + strconv.Itoa(ai.MaxConcurrency) + "). Chat, agent steps and ghost text all count. A request over the limit waits before it is sent; Stop ends the wait. Use it when parallel agent steps get \"rate limit\" (HTTP 429) answers. No entry: no limit."},
	{Key: "ai_models", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Model slots for agent profiles (ai/profiles.json): slot name → `{\"provider\", \"model\", \"base_url\"}`, for example `{\"gpt\": {\"provider\": \"openai\", \"model\": \"gpt-5-mini\"}}`; an optional `\"reasoning\"` sets the slot's reasoning level (low … max) and `\"fallback\"` its backup models (see ai_fallback). No keys here: a slot uses the key of its provider kind (environment variable, then AI: Configure Provider…). Built-in slots: `main` (ai_provider / ai_model, can not be replaced), `quick` (the main provider with ai_inline_model) and `local` (Ollama); a slot with the name quick or local replaces the built-in one. A bad entry is left out and named in the profile errors."},
	{Key: "ai_parallel_max", Type: "int", Default: "1", Category: "AI (file only)",
		Description: "How many steps of an agent profile may run at the same time (at most " + strconv.Itoa(ai.MaxParallel) + "). With 1, steps run one after the other and profiles may not use `deps`. When it is not set, a planned run (a profile with a `plan` step, like the built-in plan profile) runs up to " + strconv.Itoa(ai.DefaultPlannedParallel) + " steps at once."},
	{Key: "ai_dial", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Changes to the effort dial (AI: Effort Dial…) by mode: low, medium, high, ultra → `{\"profile\", \"reasoning\"}`, for example `{\"ultra\": {\"profile\": \"until-done\"}, \"low\": {\"reasoning\": \"medium\"}}`. Built in: low = profile fast, think low; medium = default, medium; high = default, high; ultra = default, max. A set field replaces only that field. A mode picks the agent profile for this workspace and the reasoning level for this chat; the header chips show both. An unknown mode or level is left out and named in the errors log."},
	{Key: "ai_categories", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Step categories by name, over the built-in ones (quick, deep, visual, writing, architect, ultrabrain): `{\"ultrabrain\": {\"slot\": \"opus\", \"reasoning\": \"max\"}, \"docs\": {\"like\": \"quick\", \"tools\": \"read-only\", \"temperature\": 0.3, \"prompt_append\": \"Write for beginners.\", \"description\": \"user docs\"}}`. slot is the model slot (else the slot of the category it is like: quick or deep, default deep); tools may narrow a step's tools (none, read-only, all); temperature is 0 to 2 (sent only to models that take it); reasoning is the level of its steps (low, medium, high, xhigh, max; the think keyword can still raise it); prompt_append joins the step's prompt; description tells the planner what it is for. A profile's own categories map wins. A bad entry is left out and named in the errors log."},
	{Key: "ai_step_escalate", Type: "bool", Default: "true", Category: "AI (file only)",
		Description: "A run step that is not on the deep model may answer `ESCALATE: <why>`; it then runs once more on the deep category's model, and its card says so. false: steps are not told, and such an answer stands."},
	{Key: "ai_keep_going", Type: "bool", Default: "true", Category: "AI (file only)",
		Description: "true (the default): a chat turn that ends with open todos sends the next \"Keep going\" message by itself, until the todos are done. It stops after ai_keep_going_turns auto turns, at the ai_until_done_budget_usd budget, after 3 auto turns in a row that did not change the todos, when the AI asks you a question, when a turn fails, and at once on Stop. false: off in every chat that did not turn it on itself. AI: Toggle Keep Going While Todos Are Open changes it for one chat."},
	{Key: "ai_keep_going_turns", Type: "int", Default: strconv.Itoa(ai.DefaultKeepGoingTurns), Category: "AI (file only)",
		Description: "Most auto \"Keep going\" turns after one message of yours (1 to " + strconv.Itoa(ai.MaxKeepGoingTurns) + "). Your next message starts the count again."},
	{Key: "ai_plan_review_rounds", Type: "int", Default: "0", Category: "AI (file only)",
		Description: "0: off. 1 to 5: a reviewer on the deep model reads a planner's plan and approves it, or sends its reasons back so the planner plans again, at most this many times; then the last plan goes on (plan approval still asks). Each round is one more model request."},
	{Key: "ai_plan_file", Type: "bool", Default: "false", Category: "AI (file only)",
		Description: "true: a planned run writes its plan to .termocode/plans/<slug>.md in the workspace: the steps with their tasks, the review rounds, the verify step's evidence and how the run ended (secrets hidden). The file shows as untracked in git unless you ignore it. false (the default): no file."},
	{Key: "ai_write_needs_read", Type: "bool", Default: "true", Category: "AI (file only)",
		Description: "true (the default): in a chat, write_file on a file that already exists is refused until the chat has read it (read_file) or written it; the agent is told to read it first or to use edit_file, so it never replaces code it did not see. A new chat starts with nothing read. false: write_file overwrites at once (it still asks or shows the diff as before)."},
	{Key: "ai_step_stall_minutes", Type: "int", Default: "10", Category: "AI (file only)",
		Description: "An agent step whose model sends nothing for this many minutes is stopped and started once more; a second stall fails the step. A running tool call (a build, a card that waits for you) is no stall. 0 turns it off; at most 120."},
	{Key: "ai_model_family", Type: "string", Default: "auto", Category: "AI (file only)",
		Description: "The model family the AI's prompt is tuned for. auto (the default) reads it from the model id: gpt-*, o1…o9 and codex models (and Codex steps) are told to finish all steps in the turn, where only a real question ends it; a model whose id names up to 14B parameters (qwen2.5-coder:7b) is small: it gets fewer tools (files, terminal, git, databases, tests, code intelligence, MCP) and a system prompt cut to about 8000 tokens; Claude and other models keep the default prompt. gpt, claude or small force that family; other turns the family lines off."},
	{Key: "ai_team_mode", Type: "bool", Default: "false", Category: "AI (file only)",
		Description: "true: agent steps that run at the same time (ai_parallel_max above 1) get team tools: team_send leaves a short note for another running step, team_claim / team_release / team_claims keep a shared list of claimed files or work, so two steps do not work on the same thing. A step's claims end with it. Notes that look like secrets are refused. Experimental; false (the default): off."},
	{Key: "ai_computer_use", Type: "bool", Default: "false", Category: "AI (file only)",
		Description: "true: the chat gets computer_screenshot, computer_click, computer_type and computer_key to see and use your desktop (needs xdotool and scrot on X11, grim and ydotool on Wayland, cliclick on macOS). Every action asks, with no Always allow; autopilot and allow rules never skip it. The AI can never turn this on. Experimental; false (the default): off."},
	{Key: "worktree_dir", Type: "string", Default: "\"\"", Category: "Git (file only)",
		Description: "The folder Worktree: New… puts new worktrees in, one folder per branch. Empty: `<repo>.worktrees` next to the repository. `~` is your home folder; a relative path is relative to the repository. Read when the form opens."},
	{Key: "ai_worktrees", Type: "enum", Default: "auto", Category: "AI (file only)", Choices: []string{"auto", "off"},
		Description: "auto: in a git repository, each agent step that runs at the same time as another writing step works in its own git worktree (branch termocode/agent-<id>), so they never change the same files. When it ends, its card shows the changed files with Review, Merge and Discard. off: every step works in your tree. Toggle with AI: Toggle Agent Worktrees."},
	{Key: "ai_critic", Type: "enum", Default: "auto", Category: "AI (file only)", Choices: []string{"auto", "off"},
		Description: "auto: when an agent step's own git worktree (a lane) ends with changed files, a second model (the critic) reads its diff before you merge it. It gets the diff as text only (no tools; known secrets hidden). The card shows critic ok or critic: problems; Critic shows the notes, asks again or puts them in the chat box. Merge while the critic lists problems asks first (Cancel first). off: no critic review. Toggle with AI: Toggle Critic Review."},
	{Key: "ai_critic_slot", Type: "string", Default: "\"\"", Category: "AI (file only)",
		Description: "The model slot the critic runs on. Empty: the other built-in model than the step's (quick for a step on main, main for every other step; main when quick is not set up)."},
	{Key: "ai_plan_approval", Type: "enum", Default: "ask", Category: "AI (file only)", Choices: []string{"ask", "auto", "always"},
		Description: "ask: before an agent run starts a step that changes files or runs commands, the chat shows the plan (steps, models, budget) with Deny, Approve and Edit; a read-only plan runs at once. auto: plans run without asking. always: every plan asks, read-only ones too. AI: Toggle Plan Approval turns it on or off for one chat."},
	{Key: "ai_autopilot", Type: "enum", Default: "off", Category: "AI (file only)", Choices: []string{"off", "low", "medium"},
		Description: "off: every mutating agent action asks (classes set to Always allow still run). low: read-only commands (ls, cat, grep, git status / diff / log) run without a card. medium: also file edits in the project, builds, tests and other local commands. High-risk actions always ask at every level: deletes, git push / pull, rm, sudo, network commands, writes outside the project or to .env, .git and key files. Step it with AI: Autopilot Level…; raising it asks on a card first."},
	{Key: "ai_approval_rules", Type: "object[]", Default: "[]", Category: "AI (file only)",
		Description: "Your own approval rules, checked before autopilot, first match wins: a list of {\"tool\": name or glob, \"match\": optional glob over the card text such as \"Run: go test *\", \"action\": allow, deny or ask}. deny refuses the call without a card; allow skips the card (not for a high-risk call); ask always shows it."},
	{Key: "ai_guardian", Type: "string", Default: "(none)", Category: "AI (file only)",
		Description: "A model slot (for example quick) that checks each medium-risk action autopilot would run. It answers allow or sends the action back to you with a reason on the card. It never allows what a rule denies or a high-risk action. Empty or off: no guardian."},
	{Key: "ai_compact", Type: "enum", Default: "auto", Category: "AI (file only)", Choices: []string{"auto", "off"},
		Description: "auto: when a chat fills about 80% of the model's context window, or the provider says the context is too long, the older turns are summarised by the quick model (one extra request) and the chat shows \"Earlier chat summarised\". The model then gets the summary instead of those turns; rules, memory and todos are kept. off: never summarise (a long chat can fail with \"context too long\")."},
	{Key: "ai_cli_resume", Type: "enum", Default: "on", Category: "AI (file only)", Choices: []string{"on", "off"},
		Description: "on: a chat's profile step that runs Codex or Claude Code goes on in the CLI's own session on the next turn (codex exec resume, claude --resume), so it knows the earlier turns. When there is no session, the resume fails, or the step now runs another CLI, model or profile, the recent turns (the newest kept, at most 16 KB) go before the new message instead. off: every turn starts a new session with the recent turns in the prompt."},
	{Key: "ai_tool_turns", Type: "int", Default: "3", Category: "AI (file only)",
		Description: "How many of the chat's last turns keep their tool calls and results (file reads, command output, errors) for the next turns, so the model does not read the same file again. Each result is kept up to 16 KB (a turn up to 96 KB, secrets hidden) in the chat file. Older turns, and turns that ran on another provider, are sent as the short tool lines (\"[tools I ran]\"). 0: only the short lines; at most 20."},
	{Key: "ai_memory_recall", Type: "enum", Default: "on", Category: "AI (file only)", Choices: []string{"on", "check", "off"},
		Description: "While memory is on: after each AI tool call of a chat, a saved lesson about the call's file or words that this chat has not seen yet is added to the tool result and the chat shows recalled: <title> (local matching, no extra request). check: the quick model is asked first if the lesson applies (one small request per new match). off: no recall."},
	{Key: "ai_web_fetch", Type: "bool", Default: "false", Category: "AI (file only)",
		Description: "true gives the AI the web_fetch tool: it reads one http(s) page as text (GET only, at most 2 MB read and 20000 characters returned, no private or local addresses, secrets blanked). Turn it on in AI: Web Tools…."},
	{Key: "ai_image_gen", Type: "bool", Default: "false", Category: "AI (file only)",
		Description: "true gives the AI the generate_image tool when the main model is on OpenAI or an OpenAI-compatible endpoint: it saves one new PNG in the workspace per call. Each call is a paid request and asks first (no Always allow). Toggle with AI: Toggle Image Generation."},
	{Key: "ai_image_model", Type: "string", Default: "gpt-image-1", Category: "AI (file only)",
		Description: "The images model generate_image asks. It must return image data (b64_json), not a link."},
	{Key: "ai_web_search", Type: "enum", Default: "off", Category: "AI (file only)", Choices: []string{"off", "brave", "tavily", "exa"},
		Description: "Gives the AI the web_search tool with this provider. The key is the secret web_search_key (AI: Web Tools… → Set the search key…), else BRAVE_API_KEY, TAVILY_API_KEY or EXA_API_KEY. A search sends the query to the provider."},
	{Key: "secret_store", Type: "enum", Default: "auto", Category: "AI (file only)", Choices: []string{"auto", "keyring", "age", "plain"},
		Description: "Where AI keys, sign-ins, MCP secrets and database passwords are kept. auto: the OS keyring when one answers (not over SSH, not on Termux), else an encrypted file (secrets.age, a passphrase asked once while termocode runs); never the plain file. keyring or age uses only that one (keyring with no keyring is an error, not a fallback). plain: the old ai/credentials.json (mode 0600), by choice only. An existing plain ai/credentials.json stays in use under auto until you move it (the card at start, or AI: Move Secrets to a Safer Store…). The choice is recorded in secrets.json."},
	{Key: "secret_lock_minutes", Type: "int", Default: "0", Category: "AI (file only)",
		Description: "Lock the encrypted secret file after this many idle minutes (0 = never; the passphrase stays until AI: Lock Secrets or quit). Each use of a secret starts the count again. Only while the file is unlocked does one timer run; none with 0, for the OS keyring or for the plain file. Read when the file is unlocked."},
	{Key: "mcp_trusted", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Project MCP servers you allowed with \"Always allow\": server name → hash of its mcp.json entry. A changed entry asks again. Written by the trust dialog and AI: MCP Servers…."},
	{Key: "mcp_disabled_tools", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "MCP tools you turned off: server name → tool names. Off tools are not sent to the AI. Turn them off or on with Space in AI: MCP Servers… → a server → Show tools."},
	{Key: "mcp_channels", Type: "array", Default: "[]", Category: "AI (file only)",
		Description: "MCP servers that may push a message into the chat by themselves (notifications/claude/channel). The message shows as a note and a toast; it is never sent to the AI. Servers not listed here are ignored."},
	{Key: "services_on_quit", Type: "enum", Default: "ask", Category: "Services (file only)", Choices: []string{"ask", "keep", "stop"},
		Description: "On quit, the Docker Compose services termocode started in this session (never the ones that were already running): ask shows a card (Keep running and quit / Stop and quit / Cancel), keep leaves them running, stop runs docker compose stop for them first. Local services always stop with the editor."},
	{Key: "services_max_log_kb", Type: "int", Default: "16", Category: "Services (file only)",
		Description: "Cut the log text the AI's services_logs tool returns to this many KB (the newest lines stay)."},
	{Key: "containers_max_inspect_kb", Type: "int", Default: "64", Category: "Containers (file only)",
		Description: "Cut the JSON the AI's containers_inspect tool returns to this many KB. Env values, auth fields and secret-looking labels are masked before the cut."},
	{Key: "agent_transcripts", Type: "enum", Default: "off", Category: "AI (file only)", Choices: []string{"off", "read"},
		Description: "read: termocode may read the session files that Claude Code and Codex write for themselves (~/.claude/projects, ~/.codex/sessions, or CLAUDE_CONFIG_DIR / CODEX_HOME) for Agent: Chat View, Agent: Sessions… and the search inside them. Read only: termocode never writes there. Secrets are hidden before anything is drawn, and nothing from them goes to the AI or the web panel unless you send it. A file in a format termocode does not know shows \"cannot read this session\". off (the default): no file there is opened."},
	{Key: "agent_auto_continue", Type: "bool", Default: "false", Category: "AI (file only)",
		Description: "When a Claude Code or Codex tab shows its usage-limit message, the tab is named limit ↻<time> until the reset. true: one minute after the reset, termocode types continue (then Enter) into that tab, once per limit, and a toast says so. It never types while the agent works or while a y/n or permission question is on its screen. Agent: Toggle Auto-Continue sets it for one tab. false (the default): termocode only shows the limit."},
	{Key: "agent_goal_max_tokens", Type: "int", Default: "0", Category: "AI (file only)",
		Description: "The token cap of a check loop (Agent: Loop Until Check Passes…): the loop stops when the agent's account used this many tokens since the loop started. Tokens are known only from the session files, so it counts only with agent_transcripts = read. 0 (the default): no token cap; the rounds and 20 minutes a round still cap the loop."},
	{Key: "agent_accounts", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Named accounts of Claude Code and Codex, agent id → labels, e.g. {\"claude\": [\"work\", \"personal\"]}. Each account has its own config folder under termocode's config folder (agents/<agent>/<label>, only your user can open it); a tab started as that account sets CLAUDE_CONFIG_DIR or CODEX_HOME to it, so the CLI keeps that sign-in there. termocode stores only the labels and never reads the sign-in files there (with agent_transcripts = read it reads only the session files, as it does in ~/.claude); it never changes ~/.claude or ~/.codex. Add one with Agent: Accounts…."},
	{Key: "agent_account_swap", Type: "bool", Default: "false", Category: "AI (file only)",
		Description: "Allow Agent: Swap Sign-In Account… to replace the sign-in file of Claude Code (~/.claude/.credentials.json) or Codex (~/.codex/auth.json) with a saved account. The saved accounts live in the secret store; a switch shows a card (Cancel first, contents hidden), keeps the old file as <file>.termocode-backup and can be undone. Refused while an agent of that CLI runs, and not offered for Claude Code on a Mac (it keeps its sign-in in the Keychain). Off by default: Agent: Accounts… gives each account its own folder and never touches those files."},
	{Key: "agent_profiles", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "Launch profiles of the outside agents, agent id → list of {name, model, mode, env}, e.g. {\"claude\": [{\"name\": \"review\", \"model\": \"opus\", \"mode\": \"plan\"}]}. A tab started with a profile runs the CLI with its own documented flags: the model flag, the mode's permission flags (plan = read only where the CLI has it) and the env variables before it. Variables that look like secrets (KEY, TOKEN, SECRET, PASSWORD, …) or that change which programs run (PATH, LD_*) are refused: keep keys in AI: Secret Store…. A mode without permission checks shows a card (Cancel first) at every start. Add one with Agent: Profiles…."},
	{Key: "agent_hibernate_minutes", Type: "int", Default: "0", Category: "AI (file only)",
		Description: "Hibernate idle Claude Code and Codex tabs: when a tab is done or waiting with no output for this many minutes, a card asks (Keep running first; Always for this session skips it later), then termocode stops the agent's program and keeps its session id (read from its session file when agent_transcripts is read). The tab stays, marked ☾. Going back to the tab types the CLI's own resume command: the same session, or the last session of the folder when no id is known. Never a tab with a question on screen or the tab you look at. Agent: Hibernate or Wake does it at once. 0 (the default): off."},
	{Key: "mcp_server_auto_approve", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "The \"Always allow\" answers you gave on an outside agent's card (see mcp_server): agent name → tool names that run without asking for that agent. Separate from ai_auto_approve, which never applies to outside agents. The name is the agent's own claim. See and revoke them in AI: Agent Auto-Approve…."},
	{Key: "web_panel", Type: "enum", Default: "auto", Category: "Web (file only)", Choices: []string{"auto", "on", "off"},
		Description: "The web panel (experimental): your files, chats and terminals in a web browser. auto: Web: Open in Browser (or termocode web typed in a terminal) opens it on this computer in one step; it listens only on 127.0.0.1, with a one-time link. on: the same, and also over termocode ssh --web, and a script's termocode web --yes skips the card. off: nothing listens and the commands say it is off. Anyone who controls the browser tab can run any command as you. The AI can never open it. Applied when you save config.json."},
	{Key: "web_listen", Type: "enum", Default: "loopback", Category: "Web (file only)", Choices: []string{"loopback", "tailnet", "lan"},
		Description: "Where the web panel can be reached. loopback: only on this computer (127.0.0.1), or over termocode ssh --web. tailnet: also from your own devices on your Tailscale network, at https://<this computer>.<tailnet>.ts.net/; termocode runs tailscale serve while the panel runs and refuses to start when the port is public (Funnel). Needs Tailscale with HTTPS turned on. lan: from a phone or tablet on the same Wi-Fi, no Tailscale and no cloud: https on this computer's private address (192.168.x.x, 10.x.x.x or 172.16-31.x.x) and web_port (47443 when not set), with a certificate made once on this computer. Pair the device with Web: Pair a Device…; the QR code carries the certificate's fingerprint, which the termocode app pins. A browser shows a certificate warning."},
	{Key: "web_require_totp", Type: "bool", Default: "false", Category: "Web (file only)",
		Description: "A paired phone or tablet also types a 6-digit code from an authenticator app after its passkey. Set the code up first with Web: Set Up Sign-in Code… (its key is kept in your secret store, which must be unlocked when a device signs in). The one-time link from this computer does not need it."},
	{Key: "web_app_key_login", Type: "bool", Default: "false", Category: "Web (file only)",
		Description: "Lets the termocode Android app pair and sign in with a key it keeps in the phone's keystore, for phones where passkeys do not work inside the app. The owner still says yes to every pairing on this computer; this computer keeps only the public key. Off: every pairing needs a passkey."},
	{Key: "web_port", Type: "int", Default: "0", Category: "Web (file only)",
		Description: "The port the web panel listens on, on 127.0.0.1 only. 0: a free port each time. Else 1024..65535."},
	{Key: "web_idle_minutes", Type: "int", Default: "15", Category: "Web (file only)",
		Description: "A browser's sign-in ends after this many minutes with no use (1..120); a paired device signs in again by itself. The panel itself stays up while termocode runs."},
	{Key: "web_max_hours", Type: "int", Default: "12", Category: "Web (file only)",
		Description: "A browser's sign-in ends this many hours after it began (1..24); a paired device signs in again by itself. The panel itself stays up while termocode runs."},
	{Key: "web_open_browser", Type: "bool", Default: "true", Category: "Web (file only)",
		Description: "Open the one-time link in the browser of this computer when the panel starts. false: only Web: Copy Link."},
	{Key: "web_max_viewers", Type: "int", Default: "4", Category: "Web (file only)",
		Description: "How many browsers may be connected at once (1..8). One more is turned away."},
	{Key: "web_push", Type: "enum", Default: "on", Category: "Web (file only)", Choices: []string{"on", "off"},
		Description: "on: a paired phone that turned on Notify me gets a push when the AI waits for you or a run ends and no page is open. off: no push is sent at all (the phones keep their subscription, and a later on sends again). The page's own notifications are not changed."},
	{Key: "web_push_detail", Type: "enum", Default: "count", Category: "Web (file only)", Choices: []string{"none", "count", "title"},
		Description: "What a push to a paired phone says when something waits for you and the web page is closed (Notify me on the phone, over tailnet). none: only \"Something needs you\". count: how many things wait. title: the count and a fixed text for the kind (an approval, a plan, a review). Never a title, a path or a command. The push is encrypted for the phone and goes through its browser's own push service."},
	{Key: "web_phone", Type: "enum", Default: "off", Category: "Web (file only)", Choices: []string{"off", "on"},
		Description: "on: a paired phone or tablet that has the panel open keeps it running, even with its screen off, as long as its link answers. Guests and the one-time link do not. The panel stops only with Web: Stop Panel or when termocode closes. off: only real use keeps a browser's sign-in (web_idle_minutes)."},
	{Key: "web_relay", Type: "string", Default: "(none)", Category: "Web (file only)",
		Description: "The address of a relay (https://host[:port]) that lets a paired phone reach the web panel from any network, with no VPN app. The relay only passes encrypted bytes between the laptop and the phone: both ends hold the keys (from the pairing QR code), the relay holds none and cannot read or change the panel. Empty (the default): no relay. Run your own with termocode-relay (see the web panel guide: the relay). The phone pairs with Web: Pair a Device…; its key is kept in your secret store."},
	{Key: "web_approve_on_laptop", Type: "bool", Default: "false", Category: "Web (file only)",
		Description: "Who confirms a web action that needs a confirm (discard changes, a delete, a database write, a command on a server). false: the paired phone or browser that asked confirms it in the page, on a card with Cancel first and the exact action; the laptop only shows a short notice. true: it waits for a card on the laptop, as before. Viewers can never act."},
	{Key: "web_projects_max", Type: "int", Default: "4", Category: "Web (file only)",
		Description: "How many projects a paired phone may have open at once through the web panel (1..8). The panel is the one door to every project on this computer: it joins projects that already run here, and starts one that does not run only after you say yes on a card on the laptop. One more is turned away; the phone shows Projects open now and the count."},
	{Key: "web_project_idle_minutes", Type: "int", Default: "60", Category: "Web (file only)",
		Description: "A project the phone opened (it was not running on the laptop) stops after this many minutes with no use from any phone (5..240). Its views then say asleep, with Open. Projects you opened yourself on the laptop never stop by this setting."},
	{Key: "mcp_trusted_tools", Type: "object", Default: "{}", Category: "AI (file only)",
		Description: "The tool list you trusted per MCP server: server name → hash of its tools. The first list is kept by itself; when a server's tools change, termocode asks again and, until you trust the new list, every tool of that server asks first."},
	{Key: "mouse_hover", Type: "enum", Default: "auto", Category: "Appearance (file only)", Choices: []string{"auto", "off"},
		Description: "auto: the terminal reports plain pointer motion (xterm mode 1003) while termocode has focus and no text input is open, for hover labels and row highlights. off: only clicks, drags and the wheel (mode 1002), for terminals or links where motion is slow or dropped. Read at start."},
	{Key: "rtl", Type: "enum", Default: "auto", Category: "Appearance (file only)", Choices: rtl.Choices,
		Description: "Right-to-left text (Persian, Arabic, Hebrew) in the AI chat and the Markdown preview. termocode: termocode joins the letters and puts them in reading order itself, right-aligns RTL paragraphs, and asks the terminal not to reorder (BDSM, CSI 8 l). terminal: termocode sends the text unchanged and the terminal does it. off: unchanged text, no request to the terminal. auto: terminal on Konsole and mlterm (they always reorder), else termocode. Read at start."},
	{Key: "terminal_skip_shell", Type: "string[]", Default: "[]", Category: "Terminal (file only)",
		Description: "Actions (keymap.json names) whose keys reach termocode while the terminal has focus. Other Ctrl keys go to the shell. Quit (Ctrl+Q) and ContextHelp (Shift+F1) are in the list by default; add a name, or remove one with \"-Name\" (for example `[\"QuickOpen\", \"-Quit\"]`)."},
	{Key: "terminal_restore", Type: "bool", Default: "true", Category: "Terminal (file only)",
		Description: "After a restart of termocode, the terminal tabs of the project come back: each tab and split pane gets a fresh shell in the folder it was in, and the same tab and pane have focus. Output, scrollback and environment values are never kept. A pane that was running a program shows its name. A folder that is gone starts in the project folder. false: the panel starts empty. Read at start."},
	{Key: "terminal_restore_commands", Type: "bool", Default: "false", Category: "Terminal (file only)",
		Description: "With terminal_restore: also keep the last command line of a pane that was running a program (needs shell integration), so after a restart Enter in that pane runs it again. Command lines can hold secrets, so this is off by default; off, only the program name is kept. Read at start."},
	{Key: "terminal_shell_integration", Type: "bool", Default: "true", Category: "Terminal (file only)",
		Description: "bash, zsh and fish terminal tabs load a small script (after your own rc file) that tells termocode each command, its exit code and the folder (OSC 133 / OSC 7). It gives the tab its folder name, the \"✦ Fix?\" chip on a failed command and the CLI agent marks. false starts the shell exactly as before. Read when a terminal tab opens; needs Neovim 0.10+."},
}

// SettingsCatalog returns every config.json setting in Settings modal
// order (grouped by category), then the file-only keys.
func SettingsCatalog() []SettingEntry {
	cats := settingsCategories()
	var order []string
	byCat := map[string][]SettingEntry{}
	for _, r := range settingsRows {
		c, ok := cats[r.ID]
		if !ok {
			c = "Editor" // same fallback as newSettingsModal
		}
		if _, seen := byCat[c]; !seen {
			order = append(order, c)
		}
		byCat[c] = append(byCat[c], SettingEntry{
			ID: r.ID, Key: r.Label, Type: r.Kind, Default: r.Default, Description: r.Desc, Category: c,
			Choices: settingChoices(r.ID),
		})
	}
	var out []SettingEntry
	for _, c := range order {
		out = append(out, byCat[c]...)
	}
	return append(out, fileOnlySettings...)
}

// EnvVar is one environment variable termocode reads.
type EnvVar struct{ Name, Description string }

// EnvCatalog lists the environment variables users can set, sorted.
func EnvCatalog() []EnvVar {
	out := []EnvVar{
		{"XDG_CONFIG_HOME", "Moves the config folder to `$XDG_CONFIG_HOME/termocode`."},
		{"XDG_DATA_HOME", "Moves the data folder to `$XDG_DATA_HOME/termocode`."},
		{"TERMOCODE_FRAME_PACING", "on / off: wait for the terminal before sending more frames, so a held key stops at once on a slow line (default: on over SSH)."},
		{"TERMOCODE_FONT_DELTA", "Font size change asked of the terminal at launch (kitty with remote control only); wins over font_delta in config.json (default 0 = off)."},
		{"TERMOCODE_PROBE", "`off`: never ask the terminal what it can do at start (images, cell size, kitty keyboard); the environment decides. A terminal that did not answer is not asked again for 7 days (`$XDG_STATE_HOME/termocode/termcaps.json`)."},
		{"TERMOCODE_SYNC", "on / off: draw each frame as one (synchronized output, mode 2026), so no half-drawn frame shows on a slow link (default: on when the terminal says it supports it)."},
		{"TERMOCODE_ICON_MODE", "Icon set: `nerd_font`, `unicode` or `ascii`."},
		{"TERMOCODE_FEATURES", "`all`: every part (Databases, Containers, Kubernetes, HTTP client …) starts on. The `feature_*` keys in config.json still win; Preferences: Features… changes them."},
		{"TERMOCODE_NERD_FONT", "Legacy: `1` is the same as `TERMOCODE_ICON_MODE=nerd_font`."},
		{"TERMOCODE_PLUGINS_DIR", "Folder for the Neovim plugins termocode clones on first launch."},
		{"TERMOCODE_TOOLS_DIR", "Folder for language servers and debug adapters installed by termocode."},
		{"TERMOCODE_AI_PROVIDER", "AI provider; wins over `ai_provider` in config.json."},
		{"TERMOCODE_AI_MODEL", "AI chat model; wins over `ai_model`."},
		{"TERMOCODE_AI_BASE_URL", "AI API base URL; wins over `ai_base_url`."},
		{"TERMOCODE_AI_API_KEY", "AI API key for the selected provider; wins over saved keys."},
		{"ANTHROPIC_API_KEY", "Anthropic API key. Also selects Anthropic when no provider is set."},
		{"OPENAI_API_KEY", "OpenAI API key. Also selects OpenAI when no provider is set."},
		{"OPENROUTER_API_KEY", "OpenRouter API key."},
		{"AWS_BEARER_TOKEN_BEDROCK", "Bedrock API key for the bedrock provider; wins over the saved key."},
		{"AWS_REGION", "AWS region of the bedrock provider when `ai_base_url` is empty (default us-east-1)."},
		{"OLLAMA_HOST", "Ollama host, used for the base URL of the ollama provider."},
		{"XDG_STATE_HOME", "Moves the hot-exit backups of unsaved files to `$XDG_STATE_HOME/termocode/backup` and the local history of saved files to `$XDG_STATE_HOME/termocode/history`."},
		{"TERMOCODE_NO_SESSION", "Any value: run without a persistent session, like `--no-session`."},
		{"XDG_RUNTIME_DIR", "Folder for the persistent-session sockets (`$XDG_RUNTIME_DIR/termocode`); without it they go to `~/.cache/termocode/sessions`."},
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ── Config files ────────────────────────────────────────────────────────

// ConfigFile is one file or folder termocode reads or writes.
type ConfigFile struct {
	// Location is "config", "data", "workspace" or "other".
	Location string
	// Path is relative to the location's folder (or absolute-ish for
	// "other", e.g. "~/termocode-settings.json").
	Path    string
	Purpose string
	Format  string
	// Edit says whether hand edits are safe, and how else to change it.
	Edit string
}

// ConfigFileCatalog lists every file termocode reads or writes, in a
// fixed order (location, then path).
func ConfigFileCatalog() []ConfigFile {
	out := []ConfigFile{
		{"config", "config.json", "Settings (theme, editor, search, AI). See the settings reference.",
			"JSON object. Unknown keys are kept on save.", "Yes. Also Preferences: Open Settings (UI)."},
		{"config", "keymap.json", "Key binding overrides. See the keys reference.",
			"JSON object: key string → action name, or `\"ext:<command id>\"` for an extension command.",
			"Yes. Also Preferences: Customize Keybindings."},
		{"config", "commands.json", "User commands shown in the palette as `User: <title>`.",
			"JSON array of `{\"id\", \"title\", \"cmd\", \"cwd\"}`.", "Yes. Open with Open Config: User Commands."},
		{"config", userSnippetsFile, "User snippets, layered over the built-in ones.",
			"JSON object: scope (filetype or `*`) → trigger → body (string or array of lines).",
			"Yes. Also Snippets: Manage…."},
		{"config", "user_theme.json", "Custom color theme saved by the theme editor.",
			"JSON object: palette key (for example `BgEditor`) → hex color. Used by the `custom` theme.",
			"Yes, but Preferences: Edit Custom Theme is easier."},
		{"config", "breakpoints.json", "Saved debugger breakpoints per file (line and line text).",
			"JSON `{\"version\", \"breakpoints\": {file: [...]}}`.", "Not needed. termocode rewrites it when breakpoints change."},
		{"config", "sessions/<hash>.json", "Session of one workspace: open files, tab order, cursor positions, expanded folders, extra workspace roots, last AI chat. The name is a hash of the workspace path; the `workspace` key says which folder.",
			"JSON, written by termocode.", "No (state). Developer: Reset Session clears the current workspace's file and keeps a `.bak`."},
		{"config", "session.json", "Layout kept across all workspaces: terminal height, Actions panel, Source Control view. A session.json from before per-workspace sessions moves to `sessions/` the first time its workspace opens.",
			"JSON, written by termocode.", "No (state). Safe to delete."},
		{"config", "recents.json", "Recent files for the welcome screen and File: Open Recent….",
			"JSON array.", "No (state). Safe to delete."},
		{"config", "workspaces.json", "Recent workspace folders for File: Open Recent Workspace….",
			"JSON array.", "No (state). Safe to delete."},
		{"config", "palette_recents.json", "Recently used palette commands (shown first).",
			"JSON array of command IDs.", "No (state). Safe to delete."},
		{"config", "errors.log", "Log of error and warning toasts. `tail -f` it while debugging.",
			"Plain text, one timestamped line per entry; secrets are redacted.", "Safe to delete."},
		{"config", "settings-backup-<time>.json", "Backup written before Preferences: Import termocode Settings File….",
			"Settings bundle (same shape as an export).", "Safe to delete."},
		{"config", "extensions/<name>/", "Lua extensions: `extension.json` manifest and `init.lua`.",
			"Folder per extension.", "Yes. Extensions: New Extension… creates one."},
		{"config", "secrets.json", "Index of your saved secrets: each name, whether it is a value or a reference, the backend in use and when it changed. It never holds a secret value, only names and reference text such as `${env:NAME}`.",
			"JSON `{\"version\", \"backend\": \"keyring\"|\"age\"|\"plain\", \"entries\": {name: {\"kind\", \"ref\", \"backend\", \"updated\"}}}`.",
			"Not needed. Use AI: Secret Store… to see and forget names."},
		{"config", "secrets.age", "Your secrets in an encrypted file (age, passphrase), used when there is no OS keyring, for example over SSH or on Termux. File mode 0600. termocode asks for the passphrase once while it runs.",
			"One age file holding a JSON object `{name: value}`. Binary, not for editing.",
			"No. Back it up with care: without the passphrase it can not be read."},
		{"config", "web/devices.json", "The phones and tablets paired with the web panel (Web: Pair a Device…): name, role, and the passkey's public key and counter. No secret: a public key cannot sign in. File mode 0600 (folder 0700).",
			"JSON `{\"version\", \"devices\": [{\"id\", \"name\", \"role\", \"guest\", \"cred_id\", \"public_key\", \"sign_count\", \"user_id\", \"rp_id\", \"created\", \"last_seen\"}]}`.",
			"Use Web: Devices… to remove one. Delete the file to forget every device."},
		{"config", "ai/credentials.json", "The old plain secret file: AI API keys, Claude OAuth tokens, MCP secrets and MCP sign-ins, not encrypted. File mode 0600 (folder 0700). Used only while secret_store is plain, or until AI: Move Secrets to a Safer Store… moves it to the OS keyring or secrets.age; the file is deleted only after you confirm on a card.",
			"JSON `{\"keys\": {provider: key}, \"claude_oauth\": {...}, \"mcp_secrets\": {name: value}, \"mcp_oauth\": {server: {issuer, resource, tokens…, account}}, \"mcp_accounts\": {server: account}}`.",
			"With care. Prefer AI: Configure Provider…. Never exported by Preferences: Export termocode Settings File…."},
		{"config", "ai/credentials.json.migrated", "Empty marker written after the secrets were moved out of ai/credentials.json. While it exists termocode does not offer the move again.",
			"Empty file, mode 0600.", "Yes. Delete it to be asked again when a plain ai/credentials.json comes back."},
		{"config", "ai/profiles.json", "Your agent profiles: named pipelines of AI steps (built in: default, review, fast, local-only, plan; yours win by name, except default).",
			"JSON `{\"profiles\": {name: {\"title\", \"categories\": {\"quick\"|\"deep\": slot}, \"budget_usd\", \"steps\": [{\"id\", \"title\", \"slot\", \"category\", \"system\", \"tools\": {\"preset\": \"none\"|\"read-only\"|\"all\", \"allow\", \"deny\"}, \"output\": \"shown\"|\"folded\"|\"hidden\", \"max_steps\", \"deps\", \"plan\", \"cli\", \"provider\", \"model\"}]}}}`. At most 12 steps, system prompts up to 8 KB; `deps` needs ai_parallel_max 2 or more; at most one `plan` step; `budget_usd` pauses a run at that cost. Slots come from ai_models in config.json; a step with `provider` + `model` needs no slot; no keys in this file.",
			"Yes. A broken file is skipped (the built-in profiles stay) and the error names the line."},
		{"config", "ai/providers.json", "The AIs you connected, one per provider kind: how (an API key in the secret store, a CLI's own sign-in, a server on this machine, a server URL) and where. Profile steps with `provider` take the server URL from here. Without the file, termocode reads the list from your setup (stored keys, ai_provider).",
			"JSON `{\"providers\": {kind: {\"method\": \"key\"|\"cli\"|\"local\"|\"url\", \"cli\", \"base_url\", \"title\", \"added_at\"}}}`. No keys or passwords: a `base_url` with a user or password is refused. Unknown keys are kept.",
			"Yes. An entry with an unknown kind or method is skipped."},
		{"config", "ai/chats/*.json", "Saved AI chats (newest 50 kept).",
			"JSON, one file per chat.", "Safe to delete."},
		{"config", "mcp.json", "Your MCP servers: their tools are offered to the AI chat. See the MCP guide.",
			"The shape other apps write: `{\"mcpServers\": {name: {\"command\", \"args\", \"env\", \"cwd\"}}}` for local servers, `{\"type\": \"http\", \"url\", \"headers\"}` for remote ones, plus `readOnly`, `autoApprove`, `deny`, `timeout`, `disabled`, `oauth` (`client_id`, `client_secret`, `scopes` of a pre-registered app) and `auth` (`{\"gh\": \"<login>\"}`: the token comes from the GitHub CLI; only in this file, not in a project's). Secrets as `${secret:NAME}` (from your secret store) or `${VAR}`.",
			"Yes. Open with Open Config: MCP Servers."},
		{"data", "plugins/", "Neovim plugins cloned in the background on first launch (nvim-dap, vim-visual-multi, rainbow-delimiters).",
			"Git checkouts. `$TERMOCODE_PLUGINS_DIR` moves it.", "Delete to re-clone on next launch."},
		{"data", "tools/", "Language servers and debug adapters installed by LSP: Manage Language Servers… and DAP: Install Adapter….",
			"One folder per tool; `tools/bin` holds shims on Neovim's PATH. `$TERMOCODE_TOOLS_DIR` moves it.",
			"Use the palette commands. Delete a tool folder to remove it."},
		{"data", "tools/asked.json", "Filetypes already asked about in the \"no language server\" toast.",
			"JSON `{\"filetypes\": [...]}`.", "Safe to delete (the toasts come back)."},
		{"workspace", ".termocode/tasks.json", "Workspace tasks for Tasks: Run Task….",
			"VS Code style tasks: `label`, `command`, `args`, `cwd`, `env`, `group`, `problemMatcher`.",
			"Yes. Tasks: Configure Tasks creates it."},
		{"workspace", ".termocode/services.json", "Local dev services for the Services view (and the compose file / profiles to use).",
			"JSONC: `compose` {`file`, `profiles`, `project`}, `services` [{`name`, `command`, `cwd`, `env`, `port`, `health` {`tcp` | `http`}}].",
			"Yes. Containers: Configure Services creates it. A local command asks once before its first start."},
		{"workspace", launchJSONRel, "Debug and run configurations.",
			"VS Code `launch.json` shape; comments allowed.", "Yes. Debug: Open launch.json creates it."},
		{"workspace", ".mcp.json", "Project MCP servers in the common file other apps read too. Read before .termocode/mcp.json, which wins on a name clash.",
			"Same shape as the user mcp.json.", "Yes. Same trust question as .termocode/mcp.json; `${cmd:}`, `auth.gh` and a `headersCommand` are refused."},
		{"workspace", ".termocode/mcp.json", "Project MCP servers. An entry with the same name as one in your mcp.json replaces it; `\"disabled\": true` hides it in this project.",
			"Same shape as the user mcp.json.", "Yes. termocode asks before it starts a project server the first time (and again when the entry changes)."},
		{"workspace", ".termocode/ai-profiles.json", "Project agent profiles. A profile with the same name as one of yours replaces it in this project.",
			"Same shape as ai/profiles.json; a `models` key is ignored (a project can not point you at another server).", "Yes. A broken file is skipped and the error names the line."},
		{"workspace", ".termocode/setups/<name>.json", "Shared setups: a named set of your shareable settings files (settings, keys, snippets, user commands, custom theme) for the team.",
			"The settings export format, limited to those five files; API keys, tokens and passwords are removed.", "Yes. Preferences: Save Setup to This Project… writes it; Preferences: Use a Project Setup… asks (Cancel first) before it replaces your files and saves a backup."},
		{"workspace", "AGENTS.md", "Project rules for the AI chat: they go into its system prompt (see Project rules file in the Use AI guide). A `## Code Review Rules` section is for AI reviews only: the chat does not get it.",
			"Plain text or Markdown; at most 16 KB (together with .termocode/rules.md) is used.", "Yes. termocode asks once per workspace before it uses the rules, and again when the text changes."},
		{"workspace", ".termocode/rules.md", "More project rules for the AI chat, after AGENTS.md when both exist.",
			"Same as AGENTS.md.", "Yes. Same question as AGENTS.md."},
		{"workspace", "CLAUDE.md", "Project rules for the AI chat, read like AGENTS.md. In a sub folder (also AGENTS.md there) they apply to the files below it and are added when the AI reads one.",
			"Same as AGENTS.md; at most 4 KB of a folder file is added per read.", "Yes. Same question as AGENTS.md."},
		{"workspace", ".claude/rules/*.md", "Rules for some files: `globs:` or `paths:` in the front matter choose the files; `alwaysApply: true` (or no front matter) puts them in the system prompt.",
			"Markdown or .mdc with an optional `---` front matter.", "Yes. Same question as AGENTS.md."},
		{"workspace", ".termocode/memory/lessons.md", "AI memory: lessons the AI wrote after earlier chats in this project (see Memory in the Use AI guide).",
			"Markdown; one `## <date> · <title> {#id}` section per lesson, an optional `paths:` line; at most 200 lessons and 64 KB.",
			"Yes. Written only after you turn memory on; AI: Memory… lists and forgets lessons. termocode adds `.termocode/memory/` to .gitignore."},
		{"workspace", ".editorconfig", "Indent and whitespace rules, read by Neovim's EditorConfig support.",
			"EditorConfig INI.", "Yes (read only for termocode)."},
		{"other", "~/termocode-settings.json", "Default target of Preferences: Export termocode Settings File….",
			"Settings bundle: `{\"termocode_settings\": 1, \"files\": {...}}`. State files and secrets are left out.",
			"Yes, but re-export is easier."},
		{"other", "~/.local/share/fonts/JetBrainsMonoNF/", "Nerd Font installed by `termocode setup` (Linux).",
			"Font files.", "Safe to delete."},
		{"other", "~/.docker/config.json", "Registry hosts and credential helper names for the Containers view's REGISTRIES section (`$DOCKER_CONFIG/config.json`; Podman: `$REGISTRY_AUTH_FILE` or `$XDG_RUNTIME_DIR/containers/auth.json`). termocode reads host and helper names only, never the stored logins, and never writes it.",
			"The engine's own JSON (`auths`, `credsStore`, `credHelpers`).", "Yes, with `docker login` / `docker logout`; read only for termocode."},
		{"other", "~/.cache/termocode/mcp/<name>.tools.json", "Tool list of each MCP server, so a chat turn does not start the server just to list its tools. `$XDG_CACHE_HOME` moves it.",
			"JSON, written by termocode; keyed by a hash of the server's mcp.json entry.", "Safe to delete."},
	}
	out = append(out, ConfigFile{"config", "db/history.jsonl", "Redacted SQL history, capped at 4 KB per entry; mode 0600.", "JSON lines; db_history_max trims the list.", "Databases: History… → Clear history…."}, ConfigFile{"config", "db/consoles/", "SQL consoles per workspace and connection, mode 0600.", "SQL with a -- @conn <id> header.", "Yes. Press n on a database connection."})
	return append(out, httpConfigFiles()...) // HTTP client (http_settings.go)
}

// ── Neovim-side keys ────────────────────────────────────────────────────

// EditorKey is a key handled inside Neovim (lsp_lua.go, multi_cursor.go,
// git_conflicts.go, …) rather than by the keymap package. These can not
// be changed in keymap.json.
type EditorKey struct {
	Key, Mode, Description string
}

// EditorKeyCatalog lists the Neovim-side keys termocode sets up.
func EditorKeyCatalog() []EditorKey {
	return []EditorKey{
		{"F12 / gd", "Normal", "Go to definition (LSP)."},
		{"gD", "Normal", "Go to declaration (LSP)."},
		{"gi", "Normal", "Go to implementation (LSP)."},
		{"gr / Shift+F12", "Normal", "List references (LSP)."},
		{"gt", "Normal", "Go to type definition (LSP)."},
		{"K", "Normal", "Hover documentation (LSP)."},
		{"F2", "Normal", "Rename symbol (LSP)."},
		{"Ctrl+Space", "Normal", "Signature help (LSP)."},
		{"Ctrl+Space", "Insert", "Open completion."},
		{"<leader> (wait)", "Normal", "Key hints: a box lists the next keys after the leader key (setting key_hints; Esc closes it)."},
		{"<leader>f", "Normal", "Format the buffer (LSP)."},
		{"<leader>x / <leader>X", "Normal", "In a SQL console: show the query plan of the statement at the cursor / EXPLAIN ANALYZE it (asks first, the statement runs)."},
		{"<leader>.", "Normal", "In a SQL console or file: apply the quick fix of the underlined name at the cursor (\"Did you mean …?\")."},
		{"Tab / Enter", "Insert", "Accept the completion item. Tab also accepts AI ghost text and jumps to the next snippet field."},
		{"Shift+Tab", "Insert", "Previous completion item, or previous snippet field."},
		{"Tab", "Normal, Insert", "AI next edit (marker \"⇥ next edit\"): the first Tab goes to the suggested edit and shows it, the next Tab applies it (one undo step)."},
		{"Esc", "Normal", "Dismiss the AI next edit suggestion."},
		{"Ctrl+Z / Ctrl+Y", "Insert", "Undo / redo."},
		{"Alt+Up / Alt+Down", "All", "Move the line or selection up / down."},
		{"Shift+Alt+Up / Shift+Alt+Down", "All", "Duplicate the line or selection up / down."},
		{"Ctrl+D", "Normal", "Multi-cursor: select the next match of the word."},
		{"Ctrl+Alt+Up / Ctrl+Alt+Down", "Normal, Insert", "Multi-cursor: add a cursor above / below."},
		{"]x / [x", "Normal", "Next / previous merge conflict."},
		{"Esc", "Insert", "Back to Normal mode — the editor is real Neovim."},
	}
}
