package app

import (
	"fmt"
	"strings"

	"github.com/amin-jalali/termocode/internal/ai"
	"github.com/amin-jalali/termocode/internal/picker"
)

// What the AI agent may do with each palette command (Group K1). The
// execute_action tool runs a command by id and list_actions finds ids;
// both read this map. TestAIActionPolicyCoversEveryPaletteID fails when a
// palette id has no entry, so every new command is classified on purpose.
//
//   - auto: safe, UI only or read only — runs without asking.
//   - confirm: asks the user first. Class is the "Always allow" group
//     (ide, fileWrite, git, run); class "" is destructive and always asks,
//     with no "Always allow" button.
//   - never: the AI can not run it; Reason is told to the model.

type aiGate string

const (
	aiGateAuto    aiGate = "auto"
	aiGateConfirm aiGate = "confirm"
	aiGateNever   aiGate = "never"
)

type aiActionPolicy struct {
	Gate   aiGate
	Class  string // confirm only; "" = destructive, no "Always allow"
	Reason string // never (required); a short note for the others
}

func aiAuto() aiActionPolicy                { return aiActionPolicy{Gate: aiGateAuto} }
func aiConfirm(class string) aiActionPolicy { return aiActionPolicy{Gate: aiGateConfirm, Class: class} }
func aiDestructive() aiActionPolicy         { return aiActionPolicy{Gate: aiGateConfirm} }
func aiNever(reason string) aiActionPolicy  { return aiActionPolicy{Gate: aiGateNever, Reason: reason} }

// Reasons shared by many never ids.
const (
	aiNoPicker   = "opens a picker or prompt that only the user can answer; use a typed tool"
	aiNoSession  = "ends or resets the user's session"
	aiNoUpdate   = "updates or rolls back the termocode binary; only the user decides that"
	aiNoOutside  = "acts outside the IDE (OS shell, file manager or browser)"
	aiNoAIConfig = "AI provider, credentials and approvals stay with the user"
	aiNoNested   = "starts or changes an AI chat or edit; answer in this chat instead"
	aiNoTransfer = "moves files between the user's machine and the server; user only"
	aiNoMerge    = "resolves the user's merge conflict in the merge view; user only"
)

var aiActionPolicies = map[string]aiActionPolicy{
	// ── Files and tabs ──
	"save":              aiConfirm(ai.ClassFileWrite),
	"save-all":          aiConfirm(ai.ClassFileWrite),
	"close-buffer":      aiConfirm(ai.ClassIDE),
	"reopen-closed":     aiAuto(),
	"next-buffer":       aiAuto(),
	"prev-buffer":       aiAuto(),
	"alternate-file":    aiAuto(),
	"pin-tab":           aiAuto(),
	"reload-buffer":     aiDestructive(), // drops unsaved edits
	"quick-open":        aiNever(aiNoPicker + " (open_file)"),
	"open-recent":       aiNever(aiNoPicker + " (open_file)"),
	"open-workspace":    aiNever("restarts termocode in another folder and ends this chat (workspace_folders adds a folder)"),
	"diff-files":        aiNever(aiNoPicker),
	"toggle-auto-save":  aiConfirm(ai.ClassIDE),
	"copy-file-ref":     aiConfirm(ai.ClassIDE), // overwrites the system clipboard
	"clipboard-history": aiNever(aiNoPicker),
	"quit":              aiNever("quits termocode"),

	// ── Layout and views ──
	"toggle-explorer":      aiAuto(),
	"toggle-actions-panel": aiNever("hides the AI chat the user is talking in"),
	"focus-explorer":       aiAuto(),
	"focus-editor":         aiAuto(),
	"reveal-file":          aiAuto(),
	"toggle-hidden":        aiAuto(),
	"toggle-key-hints":     aiAuto(),
	"zen-mode":             aiAuto(),
	"toggle-wrap":          aiAuto(),
	"toggle-inlay-hints":   aiAuto(),
	"split-vertical":       aiAuto(),
	"split-horizontal":     aiAuto(),
	"close-split":          aiAuto(),
	"fold-all":             aiAuto(),
	"unfold-all":           aiAuto(),
	"toggle-fold":          aiAuto(),
	"preview-md":           aiAuto(),
	"view-output":          aiAuto(),
	"output-clear":         aiConfirm(ai.ClassIDE),
	"problems-panel":       aiAuto(),
	"cheat-sheet":          aiAuto(),
	"help-guide":           aiNever(aiNoPicker),
	"help-context":         aiAuto(),
	"buffer-info":          aiAuto(),
	"error-log":            aiAuto(),
	"run-doctor":           aiAuto(),
	"open-docs":            aiAuto(),

	// ── Terminal ──
	"toggle-terminal":    aiAuto(),
	"terminal-new-tab":   aiAuto(),
	"terminal-close-tab": aiDestructive(), // kills what runs in it
	"terminal-next-tab":  aiAuto(),
	"terminal-prev-tab":  aiAuto(),
	"terminal-maximize":  aiAuto(),
	"terminal-minimize":  aiAuto(),
	// CMP-67: only the user decides who types in a terminal.
	"terminal-ai-take-over": aiNever(aiNoTermDrive),
	"terminal-ai-hand-back": aiNever(aiNoTermDrive),
	// terminal splits (terminal_split.go)
	"terminal-split-right":     aiAuto(),
	"explorer-toggle-preview":  aiAuto(), // UI only: shows or hides the preview pane
	"explorer-rename-selected": aiNever(aiNoPicker),
	"explorer-undo-rename":     aiNever("undoes the user's own bulk rename; only the user decides that"),
	"terminal-split-down":      aiAuto(),
	"terminal-close-pane":      aiDestructive(), // kills what runs in it
	"terminal-focus-next-pane": aiAuto(),
	"terminal-focus-prev-pane": aiAuto(),
	"terminal-grow-pane":       aiAuto(),
	"terminal-shrink-pane":     aiAuto(),
	"terminal-open-link":       aiNever(aiNoPicker + " (open_file)"),
	"open-shell":               aiNever(aiNoOutside),

	// ── Text edits at the cursor / in the active file ──
	"duplicate-line":  aiConfirm(ai.ClassFileWrite),
	"toggle-comment":  aiConfirm(ai.ClassFileWrite),
	"format-document": aiConfirm(ai.ClassFileWrite),
	"trim-whitespace": aiConfirm(ai.ClassFileWrite),
	"sort-asc":        aiConfirm(ai.ClassFileWrite),
	"sort-desc":       aiConfirm(ai.ClassFileWrite),
	"reverse-lines":   aiConfirm(ai.ClassFileWrite),
	"uppercase":       aiConfirm(ai.ClassFileWrite),
	"lowercase":       aiConfirm(ai.ClassFileWrite),
	"join-lines":      aiConfirm(ai.ClassFileWrite),
	"tabs-to-spaces":  aiConfirm(ai.ClassFileWrite),
	"spaces-to-tabs":  aiConfirm(ai.ClassFileWrite),
	"trim-blanks":     aiConfirm(ai.ClassFileWrite),
	"replace-in-file": aiNever(aiNoPicker + " (write_file)"),
	"snippet-picker":  aiNever(aiNoPicker),
	"snippets-manage": aiNever(aiNoPicker),

	// ── Search and navigation ──
	"find-files":         aiNever(aiNoPicker + " (search)"),
	"find-files-overlay": aiNever(aiNoPicker + " (search)"),
	"replace-workspace":  aiNever(aiNoPicker + " (search, write_file)"),
	"search-next-result": aiAuto(),
	"search-prev-result": aiAuto(),
	"goto-line":          aiNever(aiNoPicker + " (open_file with line)"),
	"problems":           aiNever(aiNoPicker + " (diagnostics)"),
	"next-diagnostic":    aiAuto(),
	"prev-diagnostic":    aiAuto(),
	"bookmark-toggle":    aiAuto(),
	"bookmark-list":      aiNever(aiNoPicker),
	"bookmark-clear":     aiConfirm(ai.ClassIDE),

	// ── LSP ──
	"hover":                       aiAuto(),
	"find-references":             aiAuto(),
	"goto-type-def":               aiAuto(),
	"goto-impl":                   aiAuto(),
	"code-actions":                aiNever(aiNoPicker),
	"code-action-apply-preferred": aiNever("applies an edit chosen by the language server; the AI uses lsp tools instead"),
	"goto-symbol-file":            aiNever(aiNoPicker + " (lsp_nav)"),
	"goto-symbol-workspace":       aiNever(aiNoPicker + " (lsp_nav)"),
	"lsp-manage":                  aiNever(aiNoPicker + " (lsp_servers)"),
	// RC-6: language servers of a container workspace (container_lsp.go).
	"lsp-container-where":       aiNever(aiNoPicker),
	"lsp-container-diagnostics": aiConfirm(ai.ClassIDE),
	"lsp-mirror-refresh":        aiConfirm(ai.ClassIDE), // reads the container's code into the local cache
	"lsp-mirror-clear":          aiNever("opens a card only the user answers; it deletes the local mirror"),
	// RC-8: the tools sidecar of a container workspace (container_sidecar.go).
	"debug-sidecar-start": aiNever("opens a card only the user answers; it starts a container"),
	"debug-sidecar-stop":  aiDestructive(), // removes the sidecar termocode started

	// ── Git ──
	"git-stage":              aiConfirm(ai.ClassGit),
	"git-stage-all":          aiConfirm(ai.ClassGit),
	"git-unstage-all":        aiConfirm(ai.ClassGit),
	"git-discard-all":        aiDestructive(), // its card is Cancel-first; a safety stash is kept
	"git-clean-untracked":    aiDestructive(), // deletes new files (a safety stash is kept)
	"git-commit-push":        aiNever("commits the message the user typed in the box, then pushes; use git_commit, then git_push"),
	"git-commit-sync":        aiNever("commits the message the user typed in the box, then pushes; use git_commit, then git_push"),
	"git-stage-hunk":         aiConfirm(ai.ClassGit),
	"git-unstage-hunk":       aiConfirm(ai.ClassGit),
	"git-discard-hunk":       aiDestructive(),
	"git-stage-lines":        aiConfirm(ai.ClassGit),
	"git-unstage-lines":      aiConfirm(ai.ClassGit),
	"git-discard-lines":      aiDestructive(),
	"git-discard":            aiDestructive(),
	"git-commit":             aiNever(aiNoPicker + " (git_commit)"),
	"git-diff":               aiAuto(),
	"git-refresh":            aiAuto(),
	"git-view-toggle":        aiAuto(),
	"git-focus":              aiAuto(),
	"git-blame":              aiAuto(),
	"next-hunk":              aiAuto(),
	"prev-hunk":              aiAuto(),
	"git-push":               aiDestructive(), // changes the remote
	"git-pull":               aiConfirm(ai.ClassGit),
	"git-fetch":              aiConfirm(ai.ClassGit),
	"git-sync":               aiDestructive(), // pushes too
	"git-branch":             aiNever(aiNoPicker + " (git_branch, git_checkout)"),
	"git-branch-rename":      aiNever(aiNoPicker),
	"git-branch-delete":      aiNever(aiNoPicker),
	"git-branch-from":        aiNever(aiNoPicker + " (git_branch)"),
	"git-stash":              aiConfirm(ai.ClassGit),
	"git-stash-pop":          aiConfirm(ai.ClassGit),
	"git-stash-list":         aiNever(aiNoPicker + " (git_stash list)"),
	"git-log":                aiNever(aiNoPicker + " (git_log)"),
	"git-compare-rev":        aiNever(aiNoPicker),
	"git-stash-options":      aiNever(aiNoPicker + " (git_stash)"),
	"git-stash-actions":      aiNever(aiNoPicker + " (git_stash)"),
	"git-uncommit":           aiConfirm(ai.ClassGit),
	"git-inline-blame":       aiAuto(),
	"git-status-blame":       aiAuto(),
	"git-blame-annotate":     aiAuto(),
	"git-blame-options":      aiNever(aiNoPicker),
	"git-blame-commit":       aiAuto(),
	"git-blame-before":       aiAuto(),
	"git-line-history":       aiNever(aiNoPicker + " (git_log)"),
	"git-line-lens":          aiAuto(),
	"git-block-history":      aiNever(aiNoPicker + " (git_log)"),
	"git-rev-prev":           aiAuto(),
	"git-rev-next":           aiAuto(),
	"git-history":            aiNever(aiNoPicker),
	"git-tags":               aiNever(aiNoPicker),
	"git-conflict-next":      aiAuto(),
	"git-conflict-prev":      aiAuto(),
	"git-conflict-ours":      aiConfirm(ai.ClassFileWrite),
	"git-conflict-theirs":    aiConfirm(ai.ClassFileWrite),
	"git-conflict-both":      aiConfirm(ai.ClassFileWrite),
	"git-clone":              aiNever("clones into a folder outside the workspace and opens it"),
	"git-ci":                 aiNever(aiNoPicker),
	"layout-open":            aiNever(layoutNoAI),
	"layout-save":            aiNever(layoutNoAI),
	"layout-delete":          aiNever(layoutNoAI),
	"layout-reset":           aiNever(layoutNoAI),
	"git-ci-fix":             aiNever(aiNoNested),
	"update-check":           aiNever(aiNoUpdate),
	"update-rollback":        aiNever(aiNoUpdate),
	"git-pr-list":            aiAuto(), // read only: a list of open pull requests
	"git-pr-filter":          aiAuto(), // read only: a filtered list of pull requests
	"git-pr-mine":            aiAuto(), // read only: the user's pull requests and review requests
	"git-pr-create":          aiNever("publishes a pull request in the user's name; only the user creates one"),
	"git-rebase":             aiNever(aiNoPicker),
	"git-fixup":              aiNever(aiNoPicker),
	"git-rebase-status":      aiNever(aiNoPicker),
	"git-undo":               aiNever(aiNoGitUndo),
	"git-redo":               aiNever(aiNoGitUndo),
	"git-reflog":             aiNever(aiNoPicker),
	"git-tag-create":         aiNever(aiNoPicker),
	"git-tag-delete":         aiNever(aiNoPicker),
	"git-tag-push":           aiNever(aiNoPicker),
	"git-tag-delete-remote":  aiNever(aiNoPicker),
	"git-tag-details":        aiNever(aiNoPicker),
	"git-remotes":            aiNever(aiNoPicker),
	"git-upstream-set":       aiNever(aiNoPicker),
	"git-upstream-unset":     aiConfirm(ai.ClassGit),
	"git-push-force":         aiNever("replaces commits on the remote; only the user force pushes, after typing the branch name"),
	"git-commit-history":     aiNever(aiNoPicker),
	"git-commit-edit":        aiNever("opens the commit message for the user to write; use git_commit"),
	"git-co-author":          aiNever(aiNoPicker),
	"git-ai-commit-msg":      aiNever(aiNoNested),
	"git-ai-stash":           aiNever(aiNoNested),
	"git-ai-explain-changes": aiNever(aiNoNested),
	"git-ai-explain-line":    aiNever(aiNoNested),
	"git-ai-pr-text":         aiNever(aiNoNested),

	// ── Merge view (git_merge_view.go): opening and moving around are
	// UI only; each Take changes the user's merge result, so the user
	// decides it. ──
	"git-merge-branch":                 aiNever(aiNoPicker),
	"git-merge-status":                 aiNever("its card asks the user to abort or continue a stopped merge"),
	"git-merge-open":                   aiAuto(),
	"git-merge-next":                   aiAuto(),
	"git-merge-prev":                   aiAuto(),
	"git-merge-pane":                   aiAuto(),
	"git-merge-focus":                  aiAuto(),
	"git-merge-close":                  aiAuto(),
	"git-merge-take-ours":              aiNever(aiNoMerge),
	"git-merge-take-theirs":            aiNever(aiNoMerge),
	"git-merge-take-both":              aiNever(aiNoMerge),
	"git-merge-take-both-theirs-first": aiNever(aiNoMerge),
	"git-merge-take-base":              aiNever(aiNoMerge),
	"git-merge-undo":                   aiNever(aiNoMerge),
	"git-merge-resolve":                aiNever(aiNoMerge),

	// ── Workspace, session, settings ──
	"workspace-add-folder":          aiNever(aiNoPicker + " (workspace_folders)"),
	"workspace-remove-folder":       aiNever(aiNoPicker + " (workspace_folders)"),
	"workspace-reopen-devcontainer": aiNever("making a dev container runs the project's commands after the user's trust card"),
	"workspace-open-container":      aiNever("opening a container workspace restarts termocode; it is the user's choice"),
	"reveal-fs":                     aiNever(aiNoOutside),
	"transfer-download":             aiNever(aiNoTransfer),
	"transfer-upload":               aiNever(aiNoTransfer),
	"transfer-cancel":               aiNever(aiNoTransfer),
	"transfer-reveal":               aiNever(aiNoTransfer),
	"open-url":                      aiNever(aiNoOutside),
	"reload-window":                 aiNever(aiNoSession),
	"reload-new-build":              aiNever(aiNoSession),
	"reload-new-build-later":        aiNever("the user's choice of the build that runs"),
	"detach-session":                aiNever(aiNoSession),
	"session-recap":                 aiAuto(),
	"reset-session":                 aiNever(aiNoSession),
	"pick-theme":                    aiNever(aiNoPicker),
	"open-settings-ui":              aiNever(aiNoPicker),
	"features":                      aiNever(aiNoPicker), // the user turns parts on (features.go); settings_set asks first
	"setup-show-card":               aiAuto(),
	"edit-custom-theme":             aiNever(aiNoPicker),
	"customize-keybindings":         aiNever(aiNoPicker),
	"settings-export":               aiNever("settings import / export stays with the user"),
	"settings-import":               aiNever("settings import / export stays with the user"),
	"prefs-import-editor":           aiNever("importing another editor's settings stays with the user"),
	"prefs-import-undo":             aiNever("undoing a settings import stays with the user"),
	"config-commands":               aiConfirm(ai.ClassIDE),
	"config-theme":                  aiConfirm(ai.ClassIDE),

	// ── Debug ──
	"debug-start":             aiConfirm(ai.ClassRun),
	"debug-run-nodebug":       aiConfirm(ai.ClassRun),
	"debug-restart":           aiConfirm(ai.ClassRun),
	"debug-continue":          aiConfirm(ai.ClassRun),
	"debug-step-over":         aiConfirm(ai.ClassRun),
	"debug-step-into":         aiConfirm(ai.ClassRun),
	"debug-step-out":          aiConfirm(ai.ClassRun),
	"debug-pause":             aiConfirm(ai.ClassIDE),
	"debug-stop":              aiConfirm(ai.ClassIDE),
	"debug-toggle-breakpoint": aiAuto(),
	"debug-clear-bps":         aiConfirm(ai.ClassIDE),
	"debug-show-stack":        aiAuto(),
	"debug-show-vars":         aiAuto(),
	"debug-console":           aiAuto(),
	"debug-view":              aiAuto(),
	"debug-open-launch":       aiConfirm(ai.ClassIDE), // may create launch.json
	"debug-select-config":     aiNever(aiNoPicker + " (debug_start with config)"),
	"debug-conditional-bp":    aiNever(aiNoPicker + " (debug_breakpoint with condition)"),
	"debug-logpoint":          aiNever(aiNoPicker + " (debug_breakpoint with log_message)"),
	"debug-add-watch":         aiNever(aiNoPicker + " (debug_evaluate; debug_state shows the watches)"),
	"dap-install":             aiNever(aiNoPicker + " (dap_adapters)"),

	// ── Testing ──
	"run-tests":            aiConfirm(ai.ClassRun),
	"testing-focus":        aiAuto(),
	"testing-run-all":      aiConfirm(ai.ClassRun),
	"testing-rerun-failed": aiConfirm(ai.ClassRun),
	"testing-run-file":     aiConfirm(ai.ClassRun),
	"testing-run-cursor":   aiConfirm(ai.ClassRun),
	"testing-debug-cursor": aiConfirm(ai.ClassRun),
	"testing-stop":         aiConfirm(ai.ClassIDE),
	"testing-refresh":      aiAuto(),
	"testing-collapse":     aiAuto(),
	"testing-results":      aiAuto(),

	// ── Services (services_actions.go; typed tools in ai_services_tools.go) ──
	"services-focus":          aiAuto(),
	"services-refresh":        aiAuto(),
	"services-start-all":      aiConfirm(ai.ClassServices),
	"services-stop-all":       aiConfirm(ai.ClassServices),
	"services-start":          aiNever(aiNoPicker + " (services_start)"),
	"services-stop":           aiNever(aiNoPicker + " (services_stop)"),
	"services-restart":        aiNever(aiNoPicker + " (services_restart)"),
	"services-logs":           aiNever(aiNoPicker + " (services_logs)"),
	"services-configure":      aiConfirm(ai.ClassIDE), // may create .termocode/services.json
	"services-open-compose":   aiAuto(),
	"services-compose-config": aiNever("shows values from the env files; the user's page"),
	"services-compose-run":    aiNever(aiNoPicker + " (services tools)"),
	"services-compose-watch":  aiNever("starts a long-running watch that rebuilds services; the user's"),
	"services-env-file":       aiNever(aiNoPicker),
	"services-deploy-git":     aiNever("use the typed tool compose_project op deploy_git"),
	"services-trust":          aiNever(aiNoAIConfig),

	// ── Databases (DB-3: connection management only) ──
	"db-new-console":                    aiNever(aiNoPicker),
	"db-run":                            aiNever("SQL runs require the database query tool and its guard"),
	"db-run-file":                       aiNever("SQL runs require the database query tool and its guard"),
	"db-pause-run":                      aiNever("it stops the output of a run the user started; only the user decides"),
	"db-saved-runs":                     aiNever("a saved run plays SQL and shell steps from a project file; only the user starts it"),
	"db-run-from-caret":                 aiNever("SQL runs require the database query tool and its guard"),
	"db-run-smallest":                   aiNever("SQL runs require the database query tool and its guard"),
	"db-run-ask":                        aiNever(aiNoPicker),
	"db-exec-mode":                      aiNever(aiNoPicker),
	"db-result-page-size":               aiNever(aiNoPicker),
	"db-result-goto-row":                aiNever(aiNoPicker),
	"db-result-load-all":                aiNever("SQL runs require the database query tool and its guard"),
	"db-result-row-numbers":             aiAuto(), // DBX-26: display only
	"db-result-column-types":            aiAuto(),
	"db-result-beside":                  aiNever(aiNoPicker),
	"db-result-cell-menu":               aiNever(aiNoPicker),
	"db-result-create-table":            aiNever("writes the user's clipboard"),
	"db-inline-clear":                   aiAuto(),
	"db-explain":                        aiNever(aiNoPicker + " (db_explain)"),
	"db-explain-analyze":                aiNever("use db_explain with analyze (reads only)"),
	"db-format":                         aiConfirm(ai.ClassFileWrite),
	"db-format-file":                    aiConfirm(ai.ClassFileWrite),
	"db-history":                        aiNever(aiNoPicker),
	"db-history-connection":             aiNever(aiNoPicker),
	"db-save-query":                     aiNever(aiNoPicker),
	"db-saved-queries":                  aiNever(aiNoPicker),
	"db-another-console":                aiAuto(),
	"db-ai-fix-error":                   aiNever(aiNoNested),
	"db-ai-explain-query":               aiNever(aiNoNested),
	"db-ai-generate-sql":                aiNever(aiNoNested),
	"db-cancel":                         aiAuto(),
	"db-focus":                          aiAuto(),
	"db-refresh":                        aiAuto(),
	"db-refresh-object":                 aiAuto(),
	"db-schema-cache-info":              aiAuto(),
	"db-filter":                         aiNever("the filter is typed by the user; the AI uses db_schema"),
	"db-guide":                          aiAuto(),
	"db-connect":                        aiNever("use db_connection op connect"),
	"db-disconnect":                     aiDestructive(),
	"db-test-connection":                aiAuto(),
	"db-add":                            aiNever("use db_connection op add (it asks)"),
	"db-add-tunnel":                     aiNever("use db_connection op ssh (it asks)"),
	"db-ssl":                            aiNever("use db_connection op ssl (it asks)"),
	"db-configure":                      aiDestructive(),
	"db-data":                           aiNever("Table rows are read with the database tools"),
	"db-sessions":                       aiNever("SQL runs require the database query tool and its guard"),
	"db-server-info":                    aiNever("SQL runs require the database query tool and its guard"),
	"db-cancel-session":                 aiNever("stops another session's work; only the user can choose it"),
	"db-import-connections":             aiNever("reads the user's password files and writes their connections; only the user can choose it"),
	"db-dump":                           aiNever("use db_data op dump (it asks)"),
	"db-restore":                        aiNever("use db_data op restore (it asks)"),
	"db-roles":                          aiNever("SQL runs require the database query tool and its guard"),
	"db-role-grants":                    aiNever("SQL runs require the database query tool and its guard"),
	"db-role-create":                    aiNever("changes who can log in; only the user can choose it"),
	"db-role-alter":                     aiNever("changes who can log in; only the user can choose it"),
	"db-grant":                          aiNever("changes database rights; only the user can choose it"),
	"db-revoke":                         aiNever("changes database rights; only the user can choose it"),
	"db-end-session":                    aiNever("ends another session and rolls back its transaction; only the user can choose it"),
	"db-select":                         aiNever("SQL runs require the database query tool and its guard"),
	"db-describe":                       aiAuto(),
	"db-ddl":                            aiAuto(),
	"db-goto-definition":                aiAuto(),
	"db-find-usages":                    aiAuto(),
	"db-quick-fix":                      aiConfirm(ai.ClassFileWrite),
	"db-rename":                         aiNever(aiNoPicker),
	"db-count-rows":                     aiNever("Table rows are read with the database tools"),
	"db-transaction-mode":               aiNever("use db_session op tx_mode (it asks)"),
	"db-commit":                         aiNever("use db_session op commit (it asks)"),
	"db-rollback":                       aiNever("use db_session op rollback (it asks)"),
	"db-open-sessions":                  aiNever("the user's sessions and transactions"),
	"db-console-session":                aiNever("the user's sessions and transactions"),
	"db-submit-changes":                 aiNever("the user's pending edits; use the database query tool"),
	"db-revert-changes":                 aiNever("the user's pending edits"),
	"db-result-pin":                     aiAuto(),
	"db-export":                         aiNever("use db_data op export"),
	"db-import-csv":                     aiNever("use db_data op import_csv (it asks)"),
	"db-generate-data":                  aiNever("it writes a script of rows the user reviews and runs"),
	"db-compare-schemas":                aiNever(aiNoPicker),
	"db-er-diagram":                     aiNever(aiNoPicker),
	"db-create-table":                   aiNever("changes the schema; the user reviews the DDL card (db_query for DDL)"),
	"db-alter-table":                    aiNever("changes the schema; the user reviews the DDL card (db_query for DDL)"),
	"db-dependencies":                   aiAuto(), // read only: a text buffer (db_depends.go)
	"db-er-text":                        aiAuto(), // read only: a text buffer (db_depends.go)
	"db-find-object":                    aiNever(aiNoPicker + " (db_schema)"),
	"redis-set-ttl":                     aiNever(aiNoPicker + " (redis_command)"),
	"redis-delete-key":                  aiNever(aiNoPicker + " (redis_command)"),
	"containers-focus":                  aiAuto(),
	"containers-engine-config":          aiAuto(),
	"kubernetes-show":                   aiAuto(), // read only (kube_actions.go)
	"worktree-view":                     aiAuto(), // read only (worktrees_keys.go)
	"worktree-open":                     aiNever(aiNoSession),
	"worktree-jump":                     aiNever(aiNoPicker),
	"worktree-pin":                      aiAuto(), // a pin in worktrees.json, undone with the same command
	"worktree-filter":                   aiAuto(),
	"worktree-add-folder":               aiNever("acts on the worktree the user selected in the WORKTREES view"),
	"kubernetes-refresh":                aiAuto(),
	"kubernetes-top":                    aiAuto(), // read only (kube_top.go)
	"kubernetes-helm":                   aiNever("use the typed tool kube_manage op helm_list / helm_status / helm_history / helm_rollback / helm_uninstall"),
	"kubernetes-kind":                   aiNever("use the typed tool kube_manage op objects"),
	"kubernetes-context":                aiNever("use the typed tool kube_manage op use_context"),
	"kubernetes-namespace":              aiNever("use the typed tool kube_manage op use_namespace"),
	"kubernetes-snippet":                aiNever("use the typed tool kube_manage op snippet"),
	"kubernetes-kustomize":              aiNever("use the typed tool kube_manage op kustomize"),
	"kubernetes-helm-repo-add":          aiNever("use the typed tool kube_manage op helm_repo_add"),
	"kubernetes-helm-install":           aiNever("use the typed tool kube_manage op helm_install"),
	"kubernetes-add-cluster":            aiNever("the AI never edits the kubeconfig; only the person does, after a card with the diff"),
	"kubernetes-report":                 aiAuto(),
	"kubernetes-rbac":                   aiAuto(),
	"kubernetes-hpa":                    aiAuto(),
	"kubernetes-nodes":                  aiNever("use the typed tool kube_manage op nodes / cordon / uncordon / drain"),
	"kubernetes-apply-file":             aiNever("use the typed tool kube_manage op apply"),
	"preview-dev-servers":               aiNever(aiNoPicker + "; the agent reads its dev server address with terminal_read"), // devpreview_ui.go
	"preview-open-newest":               aiNever(aiNoOutside),
	"containers-context-use":            aiNever("use the typed tool contexts_manage op use"),
	"containers-context-default":        aiNever("use the typed tool contexts_manage op default"),
	"containers-context-create":         aiNever("use the typed tool contexts_manage op add"),
	"containers-context-inspect":        aiNever("use the typed tool contexts_manage op inspect"),
	"containers-context-remove":         aiNever("use the typed tool contexts_manage op remove"),
	"containers-registry-connect":       aiNever("use the typed tool registry_manage op connect"),
	"containers-registry-signout":       aiNever("use the typed tool registry_manage op signout"),
	"containers-search":                 aiNever("use the typed tool images_manage op search"),
	"containers-browse-tags":            aiNever("use the typed tool images_manage op tags"),
	"containers-registry-catalog":       aiNever("use the typed tool registry_manage op catalog"),
	"containers-check-updates":          aiNever("use the typed tool images_manage op check_updates"),
	"containers-filter":                 aiNever("use the typed tool containers_list"),
	"containers-refresh":                aiAuto(),
	"containers-sort":                   aiNever("use the typed tool the sort order of the user's Containers view; containers_list lists every container"),
	"containers-toggle-size":            aiNever("use the typed tool a column of the user's Containers view; containers_list and containers_inspect give the sizes"),
	"containers-help":                   aiAuto(),
	"containers-start":                  aiDestructive(),
	"containers-stop":                   aiDestructive(),
	"containers-restart":                aiDestructive(),
	"containers-pause":                  aiDestructive(),
	"containers-remove":                 aiNever("use the typed tool containers_control action remove"),
	"containers-kill":                   aiNever("use the typed tool containers_control action kill"),
	"containers-rename":                 aiNever("use the typed tool containers_control action rename"),
	"containers-restart-policy":         aiNever("use the typed tool containers_control action restart_policy"),
	"containers-resources":              aiNever("use the typed tool containers_control action resources"),
	"containers-network-connect":        aiNever("use the typed tool containers_control action network_connect"),
	"containers-network-disconnect":     aiNever("use the typed tool containers_control action network_disconnect"),
	"containers-compose-down":           aiNever("use the typed tool compose_project op down / down_volumes"),
	"containers-compose-up":             aiDestructive(),
	"containers-compose-stop":           aiDestructive(),
	"containers-compose-restart":        aiDestructive(),
	"containers-logs":                   aiAuto(),
	"containers-shell":                  aiNever("use the typed tool containers_exec op shell"),
	"containers-attach":                 aiNever("use the typed tool containers_exec op attach"),
	"containers-stats":                  aiAuto(),
	"containers-inspect":                aiAuto(),
	"containers-exec-options":           aiNever("use the typed tool containers_exec op exec"),
	"containers-logs-options":           aiNever("use the typed tool containers_logs"),
	"containers-detail":                 aiAuto(),
	"containers-files":                  aiNever("use the typed tool containers_exec op files / read / upload"),
	"containers-pair-sync":              aiNever("use the typed tool containers_exec op pair_sync"),
	"containers-copy-id":                aiAuto(),
	"containers-open-port":              aiAuto(),
	"containers-open-databases":         aiNever("use the typed tool db_connection op open_container"),
	"containers-image-pull":             aiDestructive(),
	"containers-image-build":            aiNever("use the typed tool images_manage op build"),
	"containers-run-at-cursor":          aiNever("use the typed tool images_manage op build"),
	"containers-scaffold":               aiNever("use the typed tool write_file"),
	"containers-compose-snippet":        aiNever("use the typed tool write_file"),
	"containers-templates-folder":       aiAuto(),
	"containers-custom-command":         aiNever("use the typed tool runs one of the user's own custom commands (their file of programs); the AI runs commands with containers_exec op exec"),
	"containers-custom-commands-edit":   aiAuto(),
	"containers-debug-toolbox":          aiNever("use the typed tool containers_exec op debug"),
	"containers-all-contexts":           aiNever("use the typed tool contexts_list"),
	"containers-image-push":             aiNever("use the typed tool images_manage op push"),
	"containers-image-tag":              aiNever("use the typed tool images_manage op tag"),
	"containers-image-run":              aiNever("use the typed tool images_manage op run"),
	"containers-image-history":          aiAuto(),
	"containers-image-inspect":          aiAuto(),
	"containers-image-scan":             aiNever("use the typed tool images_manage op scan"),
	"containers-image-sbom":             aiNever("use the typed tool images_manage op sbom"),
	"containers-image-remove":           aiNever("use the typed tool images_manage op remove"),
	"containers-prune":                  aiNever("use the typed tool containers_prune kind containers"),
	"containers-system-prune":           aiNever("use the typed tool containers_prune kind system"),
	"containers-image-prune":            aiNever("use the typed tool containers_prune kind images"),
	"containers-network-create":         aiDestructive(),
	"containers-network-remove":         aiNever("use the typed tool containers_storage op network_remove"),
	"containers-network-prune":          aiNever("use the typed tool containers_prune kind networks"),
	"containers-volume-create":          aiDestructive(),
	"containers-volume-remove":          aiNever("use the typed tool containers_storage op volume_remove"),
	"containers-volume-prune":           aiNever("use the typed tool containers_prune kind volumes"),
	"containers-volume-disk-usage":      aiNever("use the typed tool containers_storage op disk_usage"),
	"containers-system":                 aiAuto(), // CTX-25: read-only System page
	"containers-builds":                 aiAuto(), // CTX-26: read-only Builds page
	"containers-build-detail":           aiNever("use the typed tool images_manage op build_detail"),
	"containers-build-cache-prune":      aiNever("use the typed tool containers_prune kind build-cache"),
	"containers-build-check":            aiConfirm(ai.ClassRun),
	"containers-image-save":             aiNever("use the typed tool images_manage op save"),
	"containers-image-load":             aiNever("use the typed tool images_manage op load"),
	"containers-image-import":           aiNever("use the typed tool images_manage op import"),
	"containers-image-layers":           aiAuto(), // CTX-31: read-only page of the selected image
	"containers-image-used-by":          aiAuto(),
	"containers-commit":                 aiNever("use the typed tool containers_control action commit"),
	"containers-export":                 aiNever("use the typed tool containers_control action export"),
	"containers-diff":                   aiAuto(), // read-only page of the selected container
	"containers-volume-browse":          aiNever("use the typed tool containers_storage op volume_browse"),
	"containers-volume-backup":          aiNever("use the typed tool containers_storage op volume_backup"),
	"containers-volume-restore":         aiNever("use the typed tool containers_storage op volume_restore"),
	"containers-volume-clone":           aiNever("use the typed tool containers_storage op volume_clone"),
	"containers-volume-create-options":  aiNever("use the typed tool containers_storage op volume_create"),
	"containers-network-create-options": aiNever("use the typed tool containers_storage op network_create"),
	"db-quick-doc":                      aiAuto(),
	"db-insert-hints":                   aiAuto(),
	"db-param-info":                     aiAuto(),
	"db-join-hints":                     aiAuto(),
	"db-edit-source":                    aiAuto(),
	"db-object-actions":                 aiNever("drops, empties or creates database objects; only the user can confirm the card"),
	"db-submit-source":                  aiNever("changes a database object; only the user can confirm the card"),
	"db-pending-sources":                aiNever(aiNoPicker),
	"db-virtual-objects":                aiNever("opens the user's virtual objects file for the user to edit"),
	"db-copy-table-data":                aiNever("copying rows into another table is a write the user confirms (db_query)"),
	"db-import-new-table":               aiNever("creating a table and importing rows is a write the user confirms (db_query)"),
	"db-run-dump":                       aiNever("a whole SQL file of writes runs only after the user's card (db_query, one statement each)"),
	"db-search-data":                    aiNever(aiNoPicker + " (db_search_data)"),
	"db-heatmap":                        aiAuto(),
	"db-chart":                          aiNever(aiNoPicker),
	"db-copy-as":                        aiNever(aiNoPicker),
	"db-export-tables":                  aiNever(aiNoPicker + " (db_query + write_file)"),
	"db-run-to-file":                    aiNever(aiNoPicker + " (db_query + write_file)"),
	"db-sql-intentions":                 aiNever(aiNoPicker + " (read_file + write_file)"),
	"db-sql-outline":                    aiNever("moves the user's cursor; the AI reads files with its own tools"),
	"db-switch-connection":              aiNever(aiNoAIConfig),
	"db-sql-folder-dialect":             aiNever(aiNoPicker),
	"db-highlight-usages":               aiAuto(),
	"db-embedded-sql":                   aiNever("moves the user's cursor; the AI reads files with its own tools"),
	"db-embedded-check":                 aiAuto(),
	"db-savepoint":                      aiNever("use db_session op savepoint"),
	"db-rollback-savepoint":             aiNever("use db_session op rollback_savepoint (it asks)"),
	"db-open-csv":                       aiNever("the user picks the file; the AI reads files with its own tools"),
	"db-er-path":                        aiNever(aiNoPicker),
	"db-query-log":                      aiNever("the log holds the literal values of every statement; only the user opens it"),
	"db-console-history":                aiNever(aiNoPicker),
	"db-run-container":                  aiNever("starts a container after a card only the user answers"),
	"db-cloud-discover":                 aiNever("runs the user's cloud CLI with their account; only the user starts it"),
	"db-iam-auth":                       aiNever("makes a connection run a command at each connect; only the user chooses it"),
	"db-manage-connection":              aiNever("use db_connection op edit or delete (they ask)"),
	"db-paste-connection":               aiNever("adds a connection from the clipboard; only the user does that"),
	"db-new-from-template":              aiNever("use db_connection op add (it asks)"),
	"db-tsqlt-run":                      aiNever("it runs the user's test procedures after a card only the user answers (db_query)"),
	"db-pgtap-run":                      aiNever("it runs the user's test functions after a card only the user answers (db_query)"),
	"redis-rename-key":                  aiNever(aiNoPicker + " (redis_command)"),
	"redis-copy-key":                    aiNever(aiNoPicker + " (redis_command)"),
	"redis-slowlog":                     aiNever("it runs in the user's console; use redis_command (SLOWLOG GET)"),
	"redis-search-keys":                 aiNever(aiNoPicker + " (redis_keys with a pattern)"),
	"redis-new-key":                     aiNever(aiNoPicker + " (redis_command; a write asks)"),
	"redis-json-path":                   aiNever(aiNoPicker + " (redis_command JSON.GET)"),
	"redis-key-module-info":             aiNever("it shows on the user's result page; use redis_command (TS.INFO, BF.INFO, …)"),
	"redis-modules":                     aiNever("it runs in the user's console; use redis_command (MODULE LIST)"),
	"redis-search-indexes":              aiNever("it runs in the user's console; use redis_command (FT._LIST)"),
	"redis-memory":                      aiNever("it runs in the user's console; use redis_command (MEMORY STATS)"),
	"redis-pubsub-channels":             aiNever("it runs in the user's console; use redis_command (PUBSUB CHANNELS)"),
	"redis-listen":                      aiNever("it reads live messages of the user's channels; only the user starts it"),
	"redis-stream-groups":               aiNever("it shows on the user's result page; use redis_command (XINFO GROUPS)"),
	"redis-cluster-nodes":               aiNever("it runs in the user's console; use redis_command (CLUSTER NODES)"),
	"redis-export-keys":                 aiNever("it writes key values to a file after a card only the user answers"),

	// ── Tasks ──
	"tasks-run":            aiNever(aiNoPicker),
	"tasks-build":          aiConfirm(ai.ClassRun),
	"tasks-test":           aiConfirm(ai.ClassRun),
	"tasks-rerun":          aiConfirm(ai.ClassRun),
	"tasks-terminate":      aiConfirm(ai.ClassIDE),
	"tasks-configure":      aiConfirm(ai.ClassIDE), // may create tasks.json
	"tasks-clear-problems": aiAuto(),

	// ── Extensions ──
	"ext-manage-reload":          aiConfirm(ai.ClassRun), // runs extension code; also extensions(op: reload)
	"ext-manage-open-folder":     aiNever(aiNoOutside),
	"ext-manage-log":             aiAuto(), // extensions(op: log) returns the text
	"ext-manage-new":             aiNever(aiNoPicker),
	"ext-manage-new-process":     aiNever(aiNoPicker),
	"ext-manage-install-samples": aiConfirm(ai.ClassRun), // installs code that runs

	// ── AI (the model's own chat and settings) ──
	"ai-open-chat":        aiAuto(),
	"ai-new-chat":         aiNever(aiNoNested),
	"ai-history":          aiNever(aiNoNested),
	"ai-history-rename":   aiNever(aiNoNested),
	"ai-fork-chat":        aiNever(aiNoNested),
	"ai-history-delete":   aiNever("deletes saved chats; only the user may"),
	"ai-history-clear":    aiNever("deletes saved chats; only the user may"),
	"ai-explain":          aiNever(aiNoNested),
	"ai-fix":              aiNever(aiNoNested),
	"ai-edit":             aiNever(aiNoNested),
	"ai-doc":              aiNever(aiNoNested),
	"ai-property-tests":   aiNever(aiNoNested),
	"ai-attach":           aiNever("adds to the chat input; read the file with read_file"),
	"ai-apply-code":       aiNever("use write_file to change files"),
	"ai-apply-proposal":   aiNever("the user reviews proposed edits"),
	"ai-export-chat":      aiConfirm(ai.ClassFileWrite), // writes ai-chat-<date>.md
	"ai-discard-proposal": aiNever("the user reviews proposed edits"),
	"ai-review":           aiNever("the user reviews proposed edits"),
	"ai-edit-review":      aiNever(aiNoAIConfig),
	"ai-review-order":     aiNever(aiNoAIConfig),
	"ai-undo-turn":        aiNever("the user undoes the AI's changes"),
	"ai-trigger-inline":   aiNever("inline completion is for the user's typing"),
	"ai-toggle-inline":    aiConfirm(ai.ClassIDE),
	"ai-toggle-next-edit": aiConfirm(ai.ClassIDE),
	"ai-follow-agent":     aiConfirm(ai.ClassIDE),
	"ai-cancel":           aiNever("stops the model's own turn"),
	"ai-configure":        aiNever(aiNoAIConfig),
	"ai-pick-model":       aiNever(aiNoAIConfig),
	"ai-auto-approve":     aiNever(aiNoAIConfig),
	"ai-abilities":        aiNever(aiNoAIConfig),
	"ai-sign-in-claude":   aiNever(aiNoAIConfig),
	"ai-sign-out-claude":  aiNever(aiNoAIConfig),
	"ai-credentials":      aiNever(aiNoAIConfig),
	"ai-mcp-servers":      aiNever(aiNoPicker),
	"ai-mcp-insert":       aiNever(aiNoPicker),
	"ai-mcp-background":   aiNever("moves the model's own running call; the user decides"),
	"ai-mcp-profile":      aiNever(aiNoPicker),
	"ai-mcp-accounts":     aiNever(aiNoPicker), // signs out: only the user, on a card
	"ai-mcp-catalog":      aiNever(aiNoPicker),
	"ai-mcp-bundle":       aiNever(aiNoPicker),
	"ai-mcp-updates":      aiNever(aiNoAIConfig),
	"ai-mcp-connect":      aiNever(aiNoAIConfig + " (signing in to services is the user's)"),
	"ai-mcp-log":          aiAuto(),
	"ai-mcp-reset-cache":  aiNever(aiNoAIConfig),
	"ai-mcp-config":       aiNever(aiNoAIConfig),
	"mcp-import-other":    aiNever(aiNoAIConfig + " (importing servers is the user's)"),
	// Only servers that ran before (no trust card); network only.
	"ai-mcp-reconnect-all": aiConfirm(ai.ClassIDE),
	// termocode as an MCP server (mcp_serve_status.go): the user's own
	// screens; the config snippet is for the user's agents, not the chat.
	"mcp-serve-status":      aiNever(aiNoPicker),
	"mcp-serve-copy-config": aiNever(aiNoAIConfig + " (the config is for the user to paste into an agent)"),
	// The web panel gives shell access from a browser (web_tui.go).
	"web-start":       aiNever(aiNoWeb),
	"web-start-panel": aiNever(aiNoWeb),
	"web-stop":        aiNever(aiNoWeb),
	"web-copy-link":   aiNever(aiNoWeb + " (the link logs a browser in)"),
	"web-relay-stop":  aiNever(aiNoWeb),
	"web-pair":        aiNever(aiNoWeb + " (pairing lets another device in)"),
	"web-devices":     aiNever(aiNoWeb + " (who may come in)"),
	"web-totp":        aiNever(aiNoWeb + " (a second factor of the web sign-in)"),
	"web-share":       aiNever(aiNoWeb + " (lets another person watch)"),
	// Port preview (web_forward.go): opens a port of this computer to the
	// browser; only the user asks, never an agent, MCP or a project file.
	"web-forward-port":    aiNever(aiNoWeb + " (opens a port of this computer to the browser)"),
	"web-forwarded-ports": aiNever(aiNoWeb + " (the open port forwards)"),
	// Itermoc (itermoc_actions.go): the user's screen for profiles, models,
	// services and outside agents. The AI opens it with the typed tool
	// ai_view_open (ai_itermoc_tools.go); as palette commands they are the user's.
	"itermoc-open":      aiNever(itermocNoOpen),
	"itermoc-open-ai":   aiNever(itermocNoOpen),
	"itermoc-profiles":  aiNever(itermocNoOpen),
	"itermoc-models":    aiNever(itermocNoOpen),
	"itermoc-services":  aiNever(itermocNoOpen),
	"itermoc-agents":    aiNever(itermocNoOpen),
	"ai-model-slot-add": aiNever(itermocNoSlotEdit),
	"ai-add":            aiNever(addAINoAI),
	// Workflows view (workflows_keys.go, plan §5.8): opening and reading
	// are free; a run reads outside systems and may write (its writes ask
	// again on the gate card); on/off changes what runs unattended.
	"workflows":           aiAuto(),
	"workflow-new":        aiNever("starts a chat with the user; the AI drafts workflows with workflow_draft"),
	"workflow-run":        aiDestructive(), // the view's run card asks every time
	"workflow-dry-run":    aiDestructive(),
	"workflow-enable":     aiDestructive(),
	"workflow-stop":       aiDestructive(),
	"workflow-edit-file":  aiAuto(),
	"workflow-history":    aiAuto(),
	"workflow-undo-write": aiConfirm(""), // writes to outside systems again; the undo card asks
	// CMP-38: the list of trigger events only reads; each event's card
	// is the user's to answer.
	"workflow-triggers": aiAuto(),
	"workflow-pause":    aiAuto(),        // a pause only waits: no card in the view
	"workflow-retry":    aiDestructive(), // the retry card asks; its writes still ask on the gate card
	// The secret store (secrets_ui.go): unlocking and locking are the
	// user's; the AI never reads, sets or lists secrets.
	"secrets-unlock": aiNever(aiNoAIConfig),
	"secrets-lock":   aiNever(aiNoAIConfig),
	"secrets-store":  aiNever(aiNoAIConfig),
	// Moving secrets out of the plain file is the user's (U19 SS-4).
	"secrets-migrate": aiNever(aiNoAIConfig),
	// Changing the passphrase is the user's (U19 SS-8).
	"secrets-passphrase": aiNever(aiNoAIConfig),
	// Agent profiles (U20 AP-5): the model may suggest a profile (the
	// user confirms the switch); editing and trusting stay with the user.
	"ai-profile-switch": aiConfirm(ai.ClassSettings),
	"ai-profile-next":   aiNever(aiNoAIConfig + " (ai-profile-switch asks the user)"),
	"ai-profile-show":   aiNever("a read-only screen for the user; the AI already knows its own profile"),
	// Work until done (OM-3) is a profile switch: the user confirms it.
	"ai-until-done": aiConfirm(ai.ClassSettings),
	// Plan approval (G-PLAN): the AI can never approve its own plan or
	// turn the question off.
	"ai-reasoning-next": aiNever(aiNoAIConfig + "; more thinking costs the user more"),
	// The effort dial (CMP-24) sets a profile and a reasoning level at
	// once: the user's own setup, and more effort costs the user more.
	"ai-dial":          aiNever(aiNoAIConfig + "; more effort costs the user more"),
	"ai-dial-next":     aiNever(aiNoAIConfig + "; more effort costs the user more"),
	"ai-plan-approval": aiNever(aiNoAIConfig + "; the AI never approves its own plan"),
	"ai-auto-model":    aiNever(aiNoAIConfig + "; the AI never picks its own model"),
	"ai-autopilot":     aiNever(aiNoAIConfig + "; the AI never lowers its own approval cards"),
	"ai-plan-review":   aiNever("the plan card is the user's answer; the AI never approves its own plan"),
	"ai-profile-edit":  aiNever(aiNoAIConfig),
	"ai-profile-new":   aiNever(aiNoAIConfig),
	"ai-profile-form":  aiNever(aiNoAIConfig + " (the step form is for the user; a typed tool comes later)"),
	"ai-profile-trust": aiNever("trusting a project's prompts is the user's decision"),
	// Keep going (OMX-7) sends model turns that cost money: only the
	// user turns it on.
	"ai-keep-going": aiNever(aiNoAIConfig + "; extra paid turns are the user's choice"),
	// Chat schedules (CMP-43): the AI proposes its own with
	// chat_schedule_set (always a card); the palette is the user's.
	"ai-chat-schedule":   aiNever("paid turns at set times are the user's choice (chat_schedule_set asks the user)"),
	"ai-chat-unschedule": aiNever("the user's own command (chat_schedule_clear)"),
	// The side chat (OMX-30) is the user's own question.
	"ai-side": aiNever("the side chat is the user's own question beside the AI's turn"),
	// Voice input (CMP-48) listens on the user's microphone: only the user starts it.
	"ai-dictate": aiNever("it listens on the user's microphone; only the user starts it"),
	// Voice wake ("hi termo") listens on the microphone all the time it is on.
	aiWakePaletteID: aiNever("it listens on the user's microphone; only the user turns it on"),
	// Handoff (OMX-21) ends the AI's own chat; the user starts it.
	"ai-handoff": aiNever("it ends the AI's own chat; the user starts a handoff"),
	// Project rules (OM-1): the AI only gets the text in its prompt.
	"ai-rules":       aiNever("trusting a project's rules is the user's decision"),
	"ai-models-edit": aiNever(aiNoAIConfig),
	// Memory (OM-2): the AI gets no memory tool; turning it on or off and
	// forgetting lessons is the user's.
	"ai-memory":        aiNever(aiNoPicker),
	"ai-memory-toggle": aiNever(aiNoAIConfig),
	"ai-memory-learn":  aiNever(aiNoAIConfig),
	// Skills (OM-4): the AI loads them with skill_load; the picker, new
	// files and trusting a project's skills are the user's.
	"ai-skills":       aiNever(aiNoPicker),
	"help-bug-report": aiNever("only the user chooses what to export"),
	"ai-doctor":       aiNever("a local diagnostic page for the user"),
	"ai-hooks":        aiNever(aiNoPicker),
	"ai-agent-env":    aiNever(aiNoPicker),
	// Web tools reach the internet and add servers: the user turns them on.
	"ai-web-tools": aiNever(aiNoPicker),
	// Proof of work (CMP-52): the AI shoots with proof_screenshot; the
	// list and deleting the shots are the user's.
	"ai-proofs":    aiNever(aiNoPicker),
	"ai-image-gen": aiNever("image generation is paid; only the user turns it on"),
	// Ship pushes and opens pull requests: only the user starts it.
	"ai-ship":          aiNever("it pushes and opens a pull request: the user starts it"),
	"ai-ship-merge":    aiNever("it pushes, opens and merges a pull request: the user starts it and answers the merge card"),
	"acp-thread":       aiNever("it starts an outside agent program: the user starts and ends it"),
	"acp-agents-edit":  aiNever("the list names programs termocode starts: only the user edits it"),
	"ai-plan-worktree": aiNever("it leads to a push and a pull request: the user starts it"),
	// It edits other apps' config files: only the user, after the preview.
	"ai-agent-hooks": aiNever("it changes other apps' config files: the user decides after the preview"),
	"ai-agent-packs": aiNever("it writes many files into other apps' config folders: the user decides after the preview"),
	// The AGENTS view (U20 AP-9) only shows the chat's runs.
	"ai-agents": aiAuto(),
	// Agent worktrees (G-WT): merging or discarding an agent's work and
	// turning the feature off are the user's.
	"ai-worktrees":        aiNever(aiNoPicker),
	"ai-worktrees-toggle": aiNever(aiNoAIConfig),
	"ai-critic-toggle":    aiNever(aiNoAIConfig),
	// AI: Usage (AU-4) is the user's own view of tokens and money.
	"ai-usage": aiNever("a read-only screen for the user; the AI cannot read its own bill"),
	// Runs is the user's monitoring page (stop, pause and resume are theirs).
	"ai-runs":  aiNever("the user's monitoring page; it holds Stop, Pause and Resume"),
	"ai-board": aiNever("the user's board of agent work; it opens a picker and holds Resume"),

	// CMP-62: rewind and code checkpoints (ai_rewind.go, checkpoints_ui.go).
	"ai-rewind-turn":        aiNever("the user rewinds the chat and the AI's changes"),
	"ai-checkpoint-save":    aiAuto(), // saves a private git ref; changes no file
	"ai-checkpoint-restore": aiNever("the user rolls code back to a checkpoint"),

	// ── HTTP client ──
	"http-send":              aiNever("sends a network request; use http_send (gated by host and method)"),
	"http-send-pick":         aiNever(aiNoPicker + " (http_list_requests, http_send)"),
	"http-quick":             aiNever(aiNoPicker + " (http_send with method and url)"),
	"http-cancel":            aiConfirm(ai.ClassIDE), // stops the user's request
	"http-last-response":     aiAuto(),
	"http-import-collection": aiNever(aiNoPicker + " (read the file, then http_save_request)"),
	"http-export-har":        aiNever(aiNoPicker + " (writes a file the user names)"),
	"http-ws-send":           aiNever(aiNoPicker + " (http_websocket)"),
	"http-ws-close":          aiConfirm(ai.ClassIDE), // ends the user's WebSocket session
	"http-clear-script-vars": aiConfirm(ai.ClassIDE), // drops values the user's scripts set
	"http-history":           aiNever(aiNoPicker + " (http_history)"),
	"http-cookies":           aiNever(aiNoPicker + " (cookies stay with the user)"),
	"http-env-select":        aiNever(aiNoPicker + " (http_set_environment)"),
	"http-env-open":          aiAuto(),
	"http-env-open-private":  aiNever("opens the file that holds the user's secrets"),
	"http-globals-open":      aiNever("opens the global variables file, which may hold the user's tokens"),
	"http-saved":             aiNever(aiNoPicker + " (http_list_requests on http/saved.http)"),
	"http-save":              aiNever(aiNoPicker + " (http_save_request)"),
	"http-copy-curl":         aiConfirm(ai.ClassIDE), // overwrites the system clipboard
	"http-copy-snippet":      aiNever(aiNoPicker + " (http_list_requests, then write the snippet)"),
	"http-import-curl":       aiNever(aiNoPicker + " (http_save_request)"),
	"http-import-openapi":    aiNever(aiNoPicker + " (http_save_request)"),
	"http-new-file":          aiNever(aiNoPicker + " (create_file)"),
	"http-save-body":         aiNever(aiNoPicker + " (http_get_last_response, write_file)"),
	"http-fields":            aiNever(aiNoPicker + " (read_file, write_file)"),
	"http-api-docs":          aiAuto(), // read-only page
	"http-gql-schema":        aiNever("sends a network request; use http_send with the introspection query"),
	"http-gql-complete":      aiNever(aiNoPicker + " (read_file, write_file)"),
	"http-gql-validate":      aiNever("may fetch the schema over the network; use http_send"),
	"http-proxy-set":         aiNever(aiNoPicker + " (read_file, write_file)"),
	"http-gql-docs":          aiNever(aiNoPicker + " (http_send with the introspection query)"),
	"http-grpc-describe":     aiNever("calls the gRPC server over the network; read the .proto files with read_file"),
	"http-mock-start":        aiConfirm(ai.ClassIDE), // listens on a 127.0.0.1 port
	"http-mock-stop":         aiConfirm(ai.ClassIDE), // stops the user's mock server
}

// aiActionPolicyFor returns the policy of a palette id, including the
// dynamic ones: extension commands (ext-…) and user commands (user-…)
// run code, so they ask with class run.
func aiActionPolicyFor(id string) (aiActionPolicy, bool) {
	if p, ok := aiActionPolicies[id]; ok {
		return p, true
	}
	if strings.HasPrefix(id, extPaletteIDPfx) || strings.HasPrefix(id, "user-") {
		return aiConfirm(ai.ClassRun), true
	}
	return aiActionPolicy{}, false
}

// aiSettingPolicies classifies every setting (SettingsCatalog keys) for
// settings_list / settings_set (ai_settings_tools.go). Every exposed
// setting asks first with class settings, so the user can "Always allow"
// them in AI: Agent Auto-Approve…; never settings are not listed.
var aiSettingPolicies = map[string]aiActionPolicy{
	"notifications":         aiNever("the user controls desktop notifications"),
	"theme":                 aiConfirm(ai.ClassSettings),
	"icons":                 aiConfirm(ai.ClassSettings),
	"animations":            aiConfirm(ai.ClassSettings),
	"images":                aiConfirm(ai.ClassSettings),
	"dashboard_logo":        aiConfirm(ai.ClassSettings),
	"font_delta":            aiConfirm(ai.ClassSettings),
	"auto_save":             aiConfirm(ai.ClassSettings),
	"word_wrap":             aiConfirm(ai.ClassSettings),
	"show_hidden":           aiConfirm(ai.ClassSettings),
	"tab_size":              aiConfirm(ai.ClassSettings),
	"key_hints":             aiConfirm(ai.ClassSettings),
	"persistent_session":    aiConfirm(ai.ClassSettings),
	"auto_reconnect":        aiConfirm(ai.ClassSettings),
	"search_max_results":    aiConfirm(ai.ClassSettings),
	"update_check":          aiConfirm(ai.ClassSettings),
	"reload_on_new_build":   aiConfirm(ai.ClassSettings),
	"ai_inline":             aiConfirm(ai.ClassSettings),
	"ai_next_edit":          aiConfirm(ai.ClassSettings),
	"mouse_hover":           aiNever("a file-only terminal setting read at start; the user edits it in config.json"),
	"rtl":                   aiNever("a file-only display setting read at start; the user edits it in config.json"),
	"terminal_skip_shell":   aiNever("decides which keys reach the shell; a file-only list the user edits in config.json"),
	"ai_inline_model":       aiNever(aiNoAIConfig),
	"ai_provider":           aiNever(aiNoAIConfig),
	"ai_model":              aiNever(aiNoAIConfig),
	"ai_base_url":           aiNever(aiNoAIConfig),
	"ai_auto_approve":       aiNever(aiNoAIConfig),
	"ai_max_steps":          aiNever(aiNoAIConfig),
	"ai_repeat_call_limit":  aiNever(aiNoAIConfig),
	"ai_edit_review":        aiNever(aiNoAIConfig),
	"ai_review_order":       aiNever(aiNoAIConfig),
	"ai_prices":             aiNever(aiNoAIConfig),
	"ai_context_windows":    aiNever(aiNoAIConfig),
	"ai_models":             aiNever(aiNoAIConfig),
	"ai_prompt_cache":       aiNever(aiNoAIConfig),
	"ai_tool_groups":        aiNever(aiNoAIConfig),
	"ai_abilities":          aiNever(aiNoAIConfig),
	"ai_reasoning":          aiNever(aiNoAIConfig),
	"ai_fallback":           aiNever(aiNoAIConfig),
	"ai_router":             aiNever(aiNoAIConfig),
	"ai_concurrency":        aiNever(aiNoAIConfig),
	"ai_parallel_max":       aiNever(aiNoAIConfig),
	"ai_worktrees":          aiNever(aiNoAIConfig),
	"ai_critic":             aiNever(aiNoAIConfig),
	"ai_critic_slot":        aiNever(aiNoAIConfig),
	"ai_compact":            aiNever(aiNoAIConfig),
	"ai_cli_resume":         aiNever(aiNoAIConfig),
	"ai_tool_turns":         aiNever(aiNoAIConfig),
	"ai_plan_approval":      aiNever(aiNoAIConfig + "; the AI never approves its own plan"),
	"ai_autopilot":          aiNever(aiNoAIConfig + "; the AI never lowers its own approval cards"),
	"ai_approval_rules":     aiNever(aiNoAIConfig + "; the AI never writes its own approval rules"),
	"ai_guardian":           aiNever(aiNoAIConfig + "; the AI never picks its own reviewer"),
	"ai_categories":         aiNever(aiNoAIConfig),
	"ai_dial":               aiNever(aiNoAIConfig),
	"ai_step_escalate":      aiNever(aiNoAIConfig),
	"ai_plan_review_rounds": aiNever(aiNoAIConfig),
	"ai_plan_file":          aiNever(aiNoAIConfig),
	"ai_write_needs_read":   aiNever(aiNoAIConfig),
	"ai_keep_going":         aiNever(aiNoAIConfig),
	"ai_keep_going_turns":   aiNever(aiNoAIConfig),
	"ai_step_stall_minutes": aiNever(aiNoAIConfig),
	"ai_model_family":       aiNever(aiNoAIConfig),
	"ai_team_mode":          aiNever(aiNoAIConfig),
	"ai_computer_use":       aiNever(aiNoAIConfig + "; the AI never turns on its own desktop control"),
	"ai_memory_recall":      aiNever(aiNoAIConfig),
	"ai_web_fetch":          aiNever(aiNoAIConfig + "; the AI never turns on its own web access"),
	"ai_web_search":         aiNever(aiNoAIConfig + "; the AI never turns on its own web access"),
	"ai_image_gen":          aiNever(aiNoAIConfig + "; image generation is paid"),
	"ai_image_model":        aiNever(aiNoAIConfig),
	// Work until done: the AI never raises its own rounds or budget.
	"ai_until_done_rounds":     aiNever(aiNoAIConfig),
	"ai_until_done_budget_usd": aiNever(aiNoAIConfig),
	// MCP servers run programs and reach outside services: their
	// settings stay with the user.
	"mcp_enabled":           aiNever(aiNoAIConfig),
	"mcp_idle_timeout":      aiNever(aiNoAIConfig),
	"mcp_call_timeout":      aiNever(aiNoAIConfig),
	"mcp_max_result_kb":     aiNever(aiNoAIConfig),
	"mcp_trust_annotations": aiNever(aiNoAIConfig),
	"mcp_share":             aiNever(aiNoAIConfig),
	"mcp_tool_search":       aiNever(aiNoAIConfig),
	"mcp_catalog_url":       aiNever(aiNoAIConfig),
	"mcp_auto_update":       aiNever(aiNoAIConfig),
	"mcp_strict":            aiNever(aiNoAIConfig),
	"mcp_trusted":           aiNever(aiNoAIConfig),
	"mcp_disabled_tools":    aiNever(aiNoAIConfig),
	"mcp_channels":          aiNever(aiNoAIConfig),
	"mcp_log_level":         aiNever(aiNoAIConfig),
	// The secret store's backend and auto-lock (secrets_ui.go).
	"secret_store":        aiNever(aiNoAIConfig),
	"secret_lock_minutes": aiNever(aiNoAIConfig),
	// Services view (services_quit.go).
	"services_on_quit":          aiConfirm(ai.ClassSettings),
	"services_max_log_kb":       aiConfirm(ai.ClassSettings),
	"containers_sections":       aiConfirm(ai.ClassSettings),
	"containers_engine":         aiConfirm(ai.ClassSettings),
	"containers_max_inspect_kb": aiConfirm(ai.ClassSettings),
	"mcp_trusted_tools":         aiNever(aiNoAIConfig),
	"mcp_oauth_port":            aiNever(aiNoAIConfig),
	// HTTP client: limits the user may let the AI change; the AI never
	// raises its own budgets or turns TLS checks off.
	"db_max_rows":          aiNever(aiNoAIConfig),
	"db_page_rows":         aiNever(aiNoAIConfig),
	"db_timeout":           aiNever(aiNoAIConfig),
	"db_history_max":       aiNever(aiNoAIConfig),
	"db_ai_max_kb":         aiNever(aiNoAIConfig), // the AI never raises its own budget
	"db_redis_separator":   aiConfirm(ai.ClassSettings),
	"db_redis_max_keys":    aiNever(aiNoAIConfig),
	"db_number_format":     aiConfirm(ai.ClassSettings), // DBX-27: display only
	"db_date_format":       aiConfirm(ai.ClassSettings),
	"db_time_format":       aiConfirm(ai.ClassSettings),
	"db_time_zone":         aiConfirm(ai.ClassSettings),
	"db_bool_style":        aiConfirm(ai.ClassSettings),
	"db_alternate_rows":    aiConfirm(ai.ClassSettings),
	"db_lob_bytes":         aiConfirm(ai.ClassSettings),
	"db_geometry_format":   aiConfirm(ai.ClassSettings),
	"db_exec_mode":         aiConfirm(ai.ClassSettings), // DBX-25: what the Run key sends
	"db_selection_split":   aiConfirm(ai.ClassSettings),
	"db_result_new_tab":    aiConfirm(ai.ClassSettings), // DBX-26: display only
	"db_auto_transpose":    aiConfirm(ai.ClassSettings),
	"db_row_numbers":       aiConfirm(ai.ClassSettings), // DBX-26: display only
	"db_column_types":      aiConfirm(ai.ClassSettings),
	"db_inline_result":     aiConfirm(ai.ClassSettings),
	"db_introspect_level":  aiConfirm(ai.ClassSettings), // DBX-29
	"db_complete_catalogs": aiConfirm(ai.ClassSettings),
	"db_csv_separator":     aiConfirm(ai.ClassSettings), // DBX-36: export shape only
	"db_csv_header":        aiConfirm(ai.ClassSettings),
	"db_csv_null":          aiConfirm(ai.ClassSettings),
	"db_export_mask":       aiNever(aiNoAIConfig), // the AI never unmasks data
	"db_sql_syntax_off":    aiNever(aiNoAIConfig), // the AI never silences the user's SQL checks
	"http_timeout":         aiConfirm(ai.ClassSettings),
	"http_max_redirects":   aiConfirm(ai.ClassSettings),
	"http_cookie_jar":      aiConfirm(ai.ClassSettings),
	"http_history_max":     aiConfirm(ai.ClassSettings),
	"http_tls_insecure":    aiNever(aiNoAIConfig),
	"http_max_body_mb":     aiNever(aiNoAIConfig),
	"http_ai_max_kb":       aiNever(aiNoAIConfig),
	"mcp_github_client_id": aiNever(aiNoAIConfig),
	// The door outside agents use to drive the IDE (mcp_serve*.go).
	"mcp_server": aiNever("lets outside agents use the IDE's tools; the user turns it on or off in Settings (MCP) or config.json"),
	// What an outside agent may do without a card: the user's answer only.
	"mcp_server_auto_approve": aiNever("what outside agents may do without asking; only the user's \"Always allow\" on their card sets it"),
	// The web panel gives shell access from a browser (web_settings.go).
	"web_panel":         aiNever(aiNoWeb),
	"web_port":          aiNever(aiNoWeb),
	"web_listen":        aiNever(aiNoWeb),
	"web_require_totp":  aiNever(aiNoWeb),
	"web_app_key_login": aiNever(aiNoWeb),
	"web_idle_minutes":  aiNever(aiNoWeb),
	"web_max_hours":     aiNever(aiNoWeb),
	"web_open_browser":  aiNever(aiNoWeb),
	"web_max_viewers":   aiNever(aiNoWeb),
	"web_push_detail":   aiNever(aiNoWeb),
	"web_phone":         aiNever(aiNoWeb),
	"web_push":          aiNever(aiNoWeb),
	// The relay (ADR 0022): another way in from anywhere; only the owner.
	"web_relay": aiNever(aiNoWeb),
	// Who confirms a web action: the AI never moves it to the page or back.
	"web_approve_on_laptop": aiNever(aiNoWeb),
	// The door (MOB-56): more open projects = more of the laptop on the phone.
	"web_projects_max":         aiNever(aiNoWeb),
	"web_project_idle_minutes": aiNever(aiNoWeb),
	// Workflows (ADR 0021): the AI may change a limit after its card; it
	// never turns workflows on or off and never widens the agent sandbox.
	"workflows_enabled":          aiNever("workflows run unattended and write to outside systems; only the user turns them on or off"),
	"workflows_parallel_max":     aiConfirm(ai.ClassSettings),
	"workflows_day_budget_usd":   aiConfirm(ai.ClassSettings),
	"workflows_missed_grace_min": aiConfirm(ai.ClassSettings),
	"workflows_history_days":     aiConfirm(ai.ClassSettings),
	"workflows_wait_hours":       aiConfirm(ai.ClassSettings),
	"workflows_agent_sandbox":    aiNever("where outside agents may write; only the user changes it"),
	"agent_os_sandbox":           aiNever("the OS sandbox around outside agents; only the user changes it"),
	"workflows_trigger_poll_min": aiConfirm(ai.ClassSettings),
	"workflows_webhook_port":     aiNever("opens a port that starts workflows from outside; only the user changes it"),

	// Git blame (GITX-3..5)
	"git_status_blame":            aiConfirm(ai.ClassSettings),
	"git_inline_blame":            aiConfirm(ai.ClassSettings),
	"git_blame_ignore_whitespace": aiConfirm(ai.ClassSettings),
	"git_blame_detect_moves":      aiConfirm(ai.ClassSettings),
	"git_line_lens":               aiConfirm(ai.ClassSettings),
}

// aiNoWeb is why the AI never touches the web panel.
const aiNoWeb = "the web panel gives shell access from a browser; only the user changes it, in config.json"

// aiListActionsMax caps list_actions results.
const aiListActionsMax = 40

// aiActionCategory is the part of a palette title before ": " ("Git" for
// "Git: Push"), or "General".
func aiActionCategory(title string) string {
	if i := strings.Index(title, ": "); i > 0 {
		return title[:i]
	}
	return "General"
}

// aiListActions is the list_actions result: palette items (never ids left
// out) matching query, at most max. Every word of the query must appear in
// the id or title; when nothing matches, the letters of the query in order
// (fuzzy) are tried.
func aiListActions(items []picker.Item, query string, max int) string {
	type row struct {
		it picker.Item
		p  aiActionPolicy
	}
	var allowed []row
	seen := map[string]bool{}
	for _, it := range items {
		p, ok := aiActionPolicyFor(it.ID)
		if !ok || p.Gate == aiGateNever || seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		allowed = append(allowed, row{it, p})
	}
	q := strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(q)
	hay := func(r row) string { return strings.ToLower(r.it.ID + " " + r.it.Title) }
	var hits []row
	for _, r := range allowed {
		h, all := hay(r), true
		for _, w := range words {
			if !strings.Contains(h, w) {
				all = false
				break
			}
		}
		if all {
			hits = append(hits, r)
		}
	}
	if len(hits) == 0 && q != "" {
		letters := strings.Join(words, "")
		for _, r := range allowed {
			if aiSubsequence(strings.ToLower(r.it.ID), letters) || aiSubsequence(strings.ToLower(r.it.Title), letters) {
				hits = append(hits, r)
			}
		}
	}
	if len(hits) == 0 {
		return fmt.Sprintf("no matching IDE commands for %q; try a shorter or different word", query)
	}
	var b strings.Builder
	for i, r := range hits {
		if i == max {
			fmt.Fprintf(&b, "\n(%d more; use a narrower query)", len(hits)-max)
			break
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "- %s: %s (%s; %s)", r.it.ID, r.it.Title, aiActionCategory(r.it.Title), r.p.Gate)
	}
	return b.String()
}

// aiSubsequence reports whether the letters of sub appear in s in order.
func aiSubsequence(s, sub string) bool {
	i := 0
	for j := 0; j < len(s) && i < len(sub); j++ {
		if s[j] == sub[i] {
			i++
		}
	}
	return i == len(sub)
}
