package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/amin-jalali/termocode/internal/activity"
	"github.com/amin-jalali/termocode/internal/anim"
	"github.com/amin-jalali/termocode/internal/confirm"
	"github.com/amin-jalali/termocode/internal/dbclient"
	"github.com/amin-jalali/termocode/internal/explorer"
	"github.com/amin-jalali/termocode/internal/features"
	"github.com/amin-jalali/termocode/internal/findbar"
	"github.com/amin-jalali/termocode/internal/git"
	"github.com/amin-jalali/termocode/internal/importview"
	"github.com/amin-jalali/termocode/internal/keymap"
	"github.com/amin-jalali/termocode/internal/menu"
	"github.com/amin-jalali/termocode/internal/nvim"
	"github.com/amin-jalali/termocode/internal/picker"
	"github.com/amin-jalali/termocode/internal/preview"
	"github.com/amin-jalali/termocode/internal/prompt"
	"github.com/amin-jalali/termocode/internal/recents"
	"github.com/amin-jalali/termocode/internal/replacebar"
	"github.com/amin-jalali/termocode/internal/search"
	"github.com/amin-jalali/termocode/internal/tabbar"
	"github.com/amin-jalali/termocode/internal/termimg"
	"github.com/amin-jalali/termocode/internal/toast"
)

// Update wraps updateInner and keeps the xterm mouse-tracking mode in sync:
// all-motion (1003) for hover, downgraded to button-only (1002) while a text
// input is focused so the SGR-fragmentation leak can't corrupt typed input.
//
// The Model is a large value (~10 KB): every conversion to tea.Model
// copies it to the heap, so the helpers below return Model and only this
// final return converts (once per message).
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	wasDatabasesVisible := m.databasesVisible()
	var cmd tea.Cmd
	// Hover labels (tooltip.go) watch every user event first.
	if t, ok := msg.(tooltipTickMsg); ok {
		cmd = m.onTooltipTick(t)
	} else if c, ok := m.tooltipHelpPress(msg); ok {
		cmd = c // "More info" on a hover label: the press goes nowhere else
	} else {
		tipCmd := m.tooltipOnInput(msg)
		m, cmd = m.update(msg)
		if tipCmd != nil {
			cmd = tea.Batch(cmd, tipCmd)
		}
		if t := m.aiActivityTick(); t != nil { // the chat's 1 s clock, only during a turn
			cmd = tea.Batch(cmd, t)
		}
		if n := m.drainCmdNotices(); n != nil { // ${cmd:} first use (secret_refs.go)
			cmd = tea.Batch(cmd, n)
		}
		if n := m.drainKeyringNotice(); n != nil { // keyring gone (secrets_failures.go)
			cmd = tea.Batch(cmd, n)
		}
		if n := m.drainAgentLater(); n != nil { // a hibernated agent resumed on a tab switch (agent_hibernate.go)
			cmd = tea.Batch(cmd, n)
		}
	}
	if wasDatabasesVisible && !m.databasesVisible() {
		m.databasesClose(true)
	}
	if pc := m.explorer.SchedulePreview(); pc != nil {
		cmd = tea.Batch(cmd, pc)
	}
	if lc := m.explorer.ScheduleLoads(); lc != nil { // container folders, off the loop (FIX-2)
		cmd = tea.Batch(cmd, lc)
	}
	if wc := m.webAfterUpdate(msg); wc != nil { // what changed goes to the web views (web_after.go)
		cmd = tea.Batch(cmd, wc)
	}
	return m, m.gateUpdate(msg, cmd)
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	if _, ok := msg.(frameTickMsg); ok {
		return m, nil // only draws (see frameGate)
	}
	m.noteGitActivity(msg)
	m.noteRecapInput(msg) // session_recap.go
	m.liveSettingsOnMsg(msg, time.Now())
	switch msg.(type) {
	case tea.FocusMsg, tea.BlurMsg:
		cmd := m.onTerminalFocus(msg)
		if mc := m.syncMouseMode(); mc != nil {
			cmd = tea.Batch(cmd, mc)
		}
		return m, cmd
	}
	prevKind := m.overlayKind()
	if _, ok := msg.(resizeFlushMsg); ok {
		m.onResizeFlush()
		return m, m.resizeAfterUpdate()
	}
	if _, ok := msg.(anim.TickMsg); ok {
		m.animTicking = false
		m.stepAnimations()
		return m, m.afterUpdateAnim(prevKind)
	}
	if tc, ok := msg.(TerminalChangedMsg); ok {
		return m, tea.Batch(m.applyTerminalChange(tc), m.recapOnAttach()) // session_recap.go
	}
	if c, ok := m.handleXferMsg(msg); ok {
		return m, c
	}
	if c, ok := m.handleImageMsg(msg); ok {
		return m, tea.Batch(c, m.afterUpdateAnim(prevKind))
	}
	if c, ok := m.handleServicesMsg(msg); ok { // services_state.go
		return m, c
	}
	if c, ok := m.handleKubeMsg(msg); ok { // kube_state.go
		return m, c
	}
	if c, ok := m.handleNowMsg(msg); ok { // now_tui.go
		return m, c
	}
	if c, ok := m.handleDevPreviewMsg(msg); ok { // devpreview_ui.go
		return m, c
	}
	if c, ok := m.handleWTMsg(msg); ok { // worktrees_state.go
		return m, c
	}
	if c, ok := m.handleContainerWSMsg(msg); ok { // container_workspace.go
		return m, c
	}
	if c, ok := m.handleContainerLSPMsg(msg); ok { // container_lsp.go
		return m, c
	}
	if c, ok := m.handleSidecarMsg(msg); ok { // container_sidecar.go
		return m, c
	}
	if c, ok := m.handleDevContainerMsg(msg); ok { // devcontainer_open.go
		return m, c
	}
	if c, ok := m.handleCIMsg(msg); ok { // ci_watch.go
		return m, c
	}
	if c, ok := m.handleAIShipMsg(msg); ok { // ai_ship.go
		return m, c
	}
	if c, ok := m.handleAgentCtlMsg(msg); ok { // agent_ctl.go
		return m, c
	}
	if ready, ok := msg.(secretsWarmReadyMsg); ok {
		return m, m.onSecretsWarmReady(ready)
	}
	if c, ok := m.handleUpdateMsg(msg); ok { // update_check.go
		return m, c
	}
	if c, ok := m.handleSelfReloadMsg(msg); ok { // selfreload.go
		return m, c
	}
	if c, ok := m.handleCrashMsg(msg); ok { // crash_ui.go
		return m, c
	}
	if c, ok := m.handlePRMsg(msg); ok { // pr_state.go
		return m, c
	}
	nm, cmd := m.updateInner(msg)
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		nm.resizeOverlays(ws.Width, ws.Height)
	}
	if animCmd := nm.afterUpdateAnim(prevKind); animCmd != nil {
		cmd = tea.Batch(cmd, animCmd)
	}
	if rc := nm.resizeAfterUpdate(); rc != nil {
		cmd = tea.Batch(cmd, rc)
	}
	// Hover card: fetch the commit metadata when the pointer moves onto a new
	// commit row in the Source Control panel.
	if hoverCmd := nm.updateHoverCommit(); hoverCmd != nil {
		cmd = tea.Batch(cmd, hoverCmd)
	}
	if sc := nm.servicesSyncWatch(); sc != nil { // the Services view shown / hidden
		cmd = tea.Batch(cmd, sc)
	}
	if sc := nm.statsSync(); sc != nil { // live container stats (containers_stats.go)
		cmd = tea.Batch(cmd, sc)
	}
	if kc := nm.kubeSync(); kc != nil { // the Kubernetes view shown / hidden (kube_state.go)
		cmd = tea.Batch(cmd, kc)
	}
	if wc := nm.worktreesSync(); wc != nil { // the WORKTREES view shown / hidden (worktrees_state.go)
		cmd = tea.Batch(cmd, wc)
	}
	nm.showWaitingHotExit()
	nm.showWaitingSecretsDeletePlain() // secrets_migrate.go
	nm.showWaitingWorkflowGate()       // workflow_gate.go
	nm.showWaitingCrashCard()
	if mode := nm.syncMouseMode(); mode != nil { // mouse_hover.go
		return nm, tea.Batch(cmd, mode)
	}
	return nm, cmd
}

// resizeOverlays gives every open overlay the new window size. Only the
// top overlay gets the resize from its router, so one lying under it (Find
// in Files under a preview) kept the old size and was drawn at it once the
// top one closed (monkey seed 1793227386945818000).
func (m *Model) resizeOverlays(w, h int) {
	if m.previewOpen {
		m.preview.SetSize(w, h)
	}
	if m.settingsModalOpen {
		m.settingsModal.SetSize(w, h)
	}
	if m.pickerOpen {
		m.picker.SetSize(w, h)
	}
	if m.recentsOpen {
		m.recents.SetSize(w, h)
	}
	if m.searchOpen {
		m.search.SetSize(w, h)
	}
	if m.promptOpen {
		m.prompt.SetSize(w, h)
	}
	if m.confirmOpen {
		m.confirm.SetSize(w, h)
	}
	if m.menuOpen {
		m.menu.SetScreenSize(w, h)
	}
}

// anyTextInputOpen reports whether to downgrade mouse tracking from all-motion
// (1003) to button/cell motion (1002). We keep this ON only for text-input
// overlays that have NO selectable list to hover — prompt, find, replace, and
// the (mouse-less) workspace search — where all-motion buys nothing but still
// risks the SGR-fragment leak into typed input.
//
// The list overlays (picker, recents, settings) are deliberately EXCLUDED so
// all-motion stays live and their rows highlight under the pointer; each of
// those already strips stray mouse-SGR runes from its filter input (see
// picker.sanitizeInput, recents.isMouseFragmentEvent, sanitizeSettingsInput),
// so the leak can't reach them.
func (m Model) anyTextInputOpen() bool {
	return m.promptOpen || m.searchOpen || m.replaceOpen || m.findOpen ||
		(m.ai != nil && m.ai.focused) // Group A: typing in the AI chat input
}

func (m Model) updateInner(msg tea.Msg) (Model, tea.Cmd) {
	// Group I: extension host messages (ext.go).
	if cmd, ok := m.updateExt(msg); ok {
		return m, cmd
	}
	// Group A: AI streaming / inline / sign-in messages run under any overlay.
	if cmd, ok := m.handleRaceMsg(msg); ok { // agent_race.go
		return m, cmd
	}
	if cmd, ok := m.handleAIMsg(msg); ok {
		m.agentRollupSync() // OMX-35: other windows see this one's agents
		return m, cmd
	}
	if cmd, ok := m.routeDebugMsg(msg); ok { // Group D (debug_state.go)
		return m, cmd
	}
	if cmd, ok := m.handleSetupMsg(msg); ok { // setup card (setup_card_ui.go)
		return m, cmd
	}
	if cmd, ok := m.handleHTTPMsg(msg); ok { // HTTP client (http_state.go)
		return m, cmd
	}
	if cmd, ok := m.handleWebMsg(msg); ok { // the web hub (web_hub.go)
		return m, cmd
	}
	// Overlay control messages always handled regardless of state.
	switch msg := msg.(type) {
	case DevActionMsg:
		return m, m.runDevAction(msg.ID)
	case dbAppendMsg:
		return m, m.databaseAppendPage(msg)
	case dbRunMsg:
		return m, m.databaseFinishRun(msg)
	case dbHistoryErrMsg:
		return m, m.dbConsoleError(msg.err)
	case dbNextMsg:
		if m.databases != nil && m.dbConsole().gen == msg.gen {
			return m, m.databaseReviewRun(msg.run)
		}
		return m, nil
	case dbTableMetaMsg:
		return m, m.onDBTableMeta(msg)
	case dbCompareSidesMsg:
		return m, m.onDBCompareSides(msg)
	case dbCompareReadyMsg:
		return m, m.onDBCompareReady(msg)
	case dbObjectDDLMsg:
		return m, m.onDBObjectDDL(msg)
	case dbERReadyMsg:
		return m, m.onDBERReady(msg)
	case dbSourceLoadedMsg:
		return m, m.onDBSourceLoaded(msg)
	case dbSourceCheckedMsg:
		return m, m.onDBSourceChecked(msg)
	case dbSourceStoredMsg:
		return m, m.onDBSourceStored(msg)
	case dbObjDepsMsg:
		return m, m.onDBObjDeps(msg)
	case dbObjDoneMsg:
		return m, m.onDBObjDone(msg)
	case dbERPathSchemaMsg:
		return m, m.onDBERPathSchema(msg)
	case dbCloudFoundMsg:
		return m, m.onDBCloudFound(msg)
	case dbVersionMsg:
		return m, m.onDBVersion(msg)
	case dbEditKeysMsg:
		return m, m.onDBEditKeys(msg)
	case dbLOBSavedMsg: // db_edit_lob.go
		return m, m.onDBLOBSaved(msg)
	case dbLOBLoadedMsg:
		return m, m.onDBLOBLoaded(msg)
	case dbSubmitMsg:
		return m, m.onDBSubmit(msg)
	case dbJobTickMsg:
		return m, m.onDBJobTick(msg)
	case dbKeepAliveMsg:
		return m, m.onDBKeepAlive(msg)
	case dbPingDoneMsg:
		return m, m.onDBPingDone(msg)
	case sessionRecapClickMsg: // session_recap.go
		return m, m.openSessionRecap()
	case dbReconnectMsg:
		return m, m.onDBReconnect(msg)
	case dbToolDoneMsg:
		return m, m.onDBToolDone(msg)
	case dbExportDoneMsg:
		return m, m.onDBExportDone(msg)
	case dbOpenCSVFilesMsg:
		return m, m.onDBOpenCSVFiles(msg)
	case dbOpenCSVMsg:
		return m, m.onDBOpenCSV(msg)
	case dbImportFilesMsg:
		return m, m.onDBImportFiles(msg)
	case dbImportPreviewMsg:
		return m, m.onDBImportPreview(msg)
	case dbImportDoneMsg:
		return m, m.onDBImportDone(msg)
	case dbCopyReadMsg: // db_copy_table.go
		return m, m.onDBCopyRead(msg)
	case dbRefreshMsg:
		return m, m.onDBRefresh(msg)
	case dbSavepointMsg:
		return m, m.onDBSavepoint(msg)
	case dbTxDoneMsg:
		return m, m.onDBTxDone(msg)
	case dbMetaMsg:
		return m, m.onDBMeta(msg)
	case dbSchemaFilesMsg: // db_schema_files.go
		return m, m.onDBSchemaFiles(msg)
	case dbRoutineMsg: // db_generate_routine.go
		return m, m.onDBRoutine(msg)
	case dbParamInfoMsg: // db_quickdoc_more.go
		return m, m.onDBParamInfo(msg)
	case dbQuickDocRowsMsg: // db_quickdoc_more.go
		return m, m.onDBQuickDocRows(msg)
	case dbGenMsg:
		return m, m.onDBGen(msg)
	case dbSearchDoneMsg:
		return m, m.onDBSearchDone(msg)
	case dbFolderDoneMsg:
		return m, m.onDBFolderDone(msg)
	case dbDumpDoneMsg:
		return m, m.onDBDumpDone(msg)
	case dbNewTableDoneMsg:
		return m, m.onDBNewTableDone(msg)
	case dbCountMsg:
		return m, m.onDBCount(msg)
	case dbColsMsg:
		return m, m.onDBCols(msg)
	case dbSourceMsg:
		return m, m.onDBSource(msg)
	case dbFullSchemaMsg:
		return m, m.onDBFullSchema(msg)
	case afterAddMsg:
		return m, m.onAfterAdd(msg)
	case afterAddRetryMsg:
		return m, m.onAfterAddRetry(msg)
	case dbDiscoverMsg:
		return m, m.onDBDiscover(msg)
	case dbConnectMsg:
		return m, m.onDBConnect(msg)
	case dbSchemaCacheMsg:
		return m, m.onDBSchemaCache(msg)
	case dbOfflineTreeMsg:
		return m, m.onDBOfflineTree(msg)
	case dbRedisTreeMsg:
		return m, m.onDBRedisTree(msg)
	case dbRedisNSScanMsg:
		return m, m.onDBRedisNSScan(msg)
	case dbRedisWriteMsg:
		return m, m.onDBRedisWrite(msg)
	case dbRedisReadMsg:
		return m, m.onDBRedisRead(msg)
	case dbRedisNewKeyCheckMsg:
		return m, m.onDBRedisNewKeyCheck(msg)
	case dbRedisListenMsg:
		return m, m.onDBRedisListen(msg)
	case dbRedisExportScanMsg:
		return m, m.onDBRedisExportScan(msg)
	case dbRedisExportDoneMsg:
		return m, m.onDBRedisExportDone(msg)
	case dbPgTAPDoneMsg:
		return m, m.onDBPgTAPDone(msg)
	case dbTSQLtDoneMsg:
		return m, m.onDBTSQLtDone(msg)
	case dbIntrospectMsg:
		return m, m.onDBIntrospect(msg)
	case dbTestMsg:
		return m, m.onDBTest(msg)
	case commitDetailMsg:
		if m.commitDetails == nil {
			m.commitDetails = map[string]git.CommitDetail{}
		}
		m.commitDetails[msg.hash] = msg.detail
		return m, nil
	case picker.SelectMsg:
		m.pickerOpen = false
		return m, m.handlePickerSelect(msg)
	// LSP / DAP installer background events (lsp_manager.go).
	case lspInstallEventMsg:
		return m, m.onToolInstallEvent(msg)
	case lspUninstallDoneMsg:
		return m, m.onToolUninstalled(msg)
	case picker.ActionMsg:
		if m.pickerKind == pickerKindDBSchemaCompare { // db_schema_files.go: Space selects
			return m, m.databaseSchemaCompareToggle(msg.ID)
		}
		if m.pickerKind == pickerKindDBGenerate { // db_generate.go: → inserts at the cursor
			m.pickerOpen = false
			return m, m.databaseGeneratePick(msg.ID, true)
		}
		if m.pickerKind == pickerKindLayoutOpen { // layout_palette.go: → previews the row
			cmd := m.onLayoutPickerAction(msg.ID)
			if m.confirmOpen {
				m.pickerOpen = false
			}
			return m, cmd
		}
		if m.pickerKind == pickerKindAgentSessions { // agent_sessions.go: → reads the session
			return m, m.onAgentSessionsAction(msg.ID)
		}
		if m.pickerKind == pickerKindMCPTools { // ai_mcp_tools.go: Space turns a tool off or on
			return m, m.onMCPToolToggle(msg.ID)
		}
		if m.pickerKind == pickerKindWTCleanup { // worktrees_cleanup.go: Space ticks
			return m, m.onWTCleanupToggle(msg.ID)
		}
		cmd, ok := m.handleAIProfilePickerAction(msg.ID)
		if ok && m.confirmOpen {
			m.pickerOpen = false
		}
		return m, cmd
	case picker.CloseMsg:
		m.pickerOpen = false
		if m.pickerKind == pickerKindWTRef { // worktrees_new.go: Esc goes back to the dialog
			m.reopenWTForm("")
			return m, nil
		}
		if cmd, ok := m.databaseTransferPickerClosed(); ok {
			return m, cmd
		}
		if m.pickerKind == pickerKindDBSave && m.databases != nil {
			m.databases.pendingConn = dbclient.Conn{}
			m.databases.pendingPassword = ""
			m.databases.pendingSSH = dbSSHSecrets{}
		}
		m.endThemePreview(false)
		if m.pickerKind == pickerKindTheme {
			_ = m.onSetupThemePicked(false)
		}
		return m, m.extOverlayClosed() // Group I: nil unless an extension pick
	case recents.SelectMsg:
		// Recents modal selection: close the overlay, open the file via
		// the editor (which also pushes the path back onto the recents
		// list), reveal it in the tree, and refocus the editor.
		m.recentsOpen = false
		if msg.Path != "" {
			m.ensureEditorWindowCurrent()
			if err := m.editor.Open(msg.Path); err != nil {
				m.err = err.Error()
			} else {
				pushRecent(msg.Path)
				m.explorer.RevealPath(msg.Path)
			}
		}
		m.focus = FocusEditor
		return m, nil
	case recents.CloseMsg:
		m.recentsOpen = false
		return m, nil
	case SettingsSelectMsg:
		// Close the settings modal then route the row ID through the
		// existing prompt-driven row handler. The prompt opens on top of
		// the dimmed editor, identical to the legacy flow.
		m.settingsModalOpen = false
		return m, m.onSettingsRowSelected(msg.ID)
	case SettingsCloseMsg:
		m.settingsModalOpen = false
		return m, nil
	case importPlanMsg:
		return m, m.onImportPlan(msg)
	case importUndoClickMsg:
		return m, m.undoLastImport()
	case devContainerClickMsg:
		return m, m.openDevContainerTools(msg.tools)
	case importview.CloseMsg:
		m.closeImport()
		return m, nil
	case importview.ApplyMsg:
		return m, m.confirmImport()
	case importview.KeysMsg:
		return m, m.importKeysHelp()
	case menu.SelectMsg:
		m.menuOpen = false
		return m, m.handleMenuSelect(msg.ID)
	case menu.CloseMsg:
		m.menuOpen = false
		return m, nil
	case findbar.SearchMsg:
		// Searches run as commands: one for an older query can come after
		// a newer one (or after Enter). The bar's text is the query.
		if m.findOpen && msg.Query != m.find.Query() {
			return m, nil
		}
		m.applySearch(msg.Query)
		return m, nil
	case findbar.FindNextMsg:
		if m.nvim != nil {
			m.syncFindQuery() // Enter before the last key's search came back
			_ = m.nvim.Command("silent! normal! n")
			// Cursor moved → searchcount().current changes; refresh the
			// indicator so "3/12" advances to "4/12" etc.
			m.find.SetMatchCount(m.fetchMatchCount())
		}
		return m, nil
	case findbar.FindPrevMsg:
		if m.nvim != nil {
			m.syncFindQuery()
			_ = m.nvim.Command("silent! normal! N")
			m.find.SetMatchCount(m.fetchMatchCount())
		}
		return m, nil
	case findbar.CloseMsg:
		m.findOpen = false
		if m.nvim != nil {
			_ = m.nvim.Command("nohlsearch")
		}
		m.applyLayout()
		return m, nil
	case findbar.ReplaceMsg:
		m.applyReplaceNext(msg.Find, msg.Replace)
		m.find.SetMatchCount(m.fetchMatchCount())
		return m, nil
	case findbar.ReplaceAllMsg:
		m.applyReplaceAll(msg.Find, msg.Replace)
		m.find.SetMatchCount(m.fetchMatchCount())
		return m, nil
	case replacebar.ReplaceNextMsg:
		m.applyReplaceNext(msg.Find, msg.Replace)
		return m, nil
	case replacebar.ReplaceAllMsg:
		m.applyReplaceAll(msg.Find, msg.Replace)
		return m, nil
	case replacebar.CloseMsg:
		m.replaceOpen = false
		if m.nvim != nil {
			_ = m.nvim.Command("nohlsearch")
		}
		m.applyLayout()
		return m, nil
	case WorkflowWriteMsg: // workflow_gate.go
		return m, m.AskWorkflowWrite(msg.Ask)
	case confirm.SelectMsg:
		m.confirmOpen = false
		return m, m.handleConfirmSelect(msg.ID)
	case confirm.CloseMsg:
		m.confirmOpen = false
		m.databaseAIAskClosed() // Esc on a card a db_* tool waits on: a cancel (ai_db_route.go)
		m.updateCardClosed()    // G-UPD: Esc drops a staged download
		if m.confirmKind == confirmKindKeyCard {
			return m, m.closeKeyCard()
		}
		if m.databases != nil && m.databases.console != nil && m.confirmKind == confirmKindDBRun {
			m.databases.console.pending = nil
		}
		m.databaseTransferClosed()
		if m.confirmKind == confirmKindContainerWSUpload { // transfer_container.go: Esc = Cancel
			m.onContainerWSUploadConfirm("cancel")
		}
		if m.nvimDead {
			// Esc: the editor is gone, so the question stays.
			m.promptNvimExited()
			return m, nil
		}
		// Esc on "Save changes?" also cancels a Close Others.
		m.closeQueue = nil
		if cmd := m.onSetupConfirmClosed(); cmd != nil {
			return m, cmd
		}
		if cmd, ok := m.layoutConfirmClosed(); ok { // layout_palette.go
			return m, cmd
		}
		return m, m.onAIConfirmClosed() // Group A: Esc denies an AI tool call
	case activity.OpenPaletteMsg: // the termocode mark at the top of the bar
		return m.dispatchWelcomeAction(keymap.ActionCommandPalette)
	case activity.SwitchMsg:
		// Settings is a one-shot action (open the modal Settings UI), not
		// a sidebar view — clicking it should pop the picker instead of
		// switching the sidebar to an empty placeholder pane.
		if msg.View == activity.ViewSettings {
			return m, m.openSettingsPicker()
		}
		return m, m.showSidebarView(msg.View)
	case activity.ToggleSidebarMsg:
		m.showExp = !m.showExp
		m.applyLayout()
		return m, nil
	case PreviewMsg:
		if msg.help != nil {
			return m, m.showHelpPage(msg)
		}
		m.closeHelp()
		if msg.Doc != nil {
			m.preview = preview.NewReader(msg.Title, msg.Badge, msg.Doc)
		} else {
			m.preview = preview.New(msg.Title, msg.Body)
		}
		m.preview.SetSize(m.w, m.h)
		m.previewOpen = true
		return m, nil
	case gitDiffReadyMsg:
		m.openSideBySideDiff(msg)
		return m, nil
	case gitCommitDiffReadyMsg:
		m.openCommitDiffBuffer(msg)
		return m, nil
	case commitViewReadyMsg:
		return m, m.onCommitViewReady(msg)
	case commitFileTextMsg:
		return m, m.onCommitFileText(msg)
	case commitFileSyntaxMsg:
		m.onCommitFileSyntax(msg)
		return m, nil
	case commitFileAtMsg:
		m.openFileAtCommit(msg)
		return m, nil
	case commitPickDoneMsg:
		return m, m.onCommitPickDone(msg)
	case rebaseTodoMsg, rebaseCheckMsg, rebaseDoneMsg, fixupCheckMsg: // git_rebase.go
		return m, m.onRebaseMsg(msg)
	case featureHintMsg: // features.go: "Turn on X?" for a part found but off
		return m, m.onFeatureHint(msg)
	case featureEnableClickMsg: // features.go: a click on "… is off"
		return m, m.setFeatureNow(msg.id, true)
	case undoPlanMsg, undoDoneMsg, redoClickMsg, redoDoneMsg, reflogListMsg: // git_undo.go
		return m, m.onUndoMsg(msg)
	case mergeStagesMsg, mergeSyncMsg, mergeResolvedMsg, mergeWholeDoneMsg: // git_merge_view.go
		return m, m.onMergeMsg(msg)
	case gitRemoteDoneMsg:
		return m, m.gitRemoteDone(msg)
	case gitMergeDoneMsg, gitOpDoneMsg: // git_merge_branch.go
		return m, m.onGitMergeBranchMsg(msg)
	case gitxDoneMsg: // gitx_hub.go
		return m, msg.apply(&m)
	case preview.CloseMsg:
		m.previewOpen = false
		m.closeHelp()
		return m, nil
	case preview.LinkMsg: // the guide viewer follows a link (help.go)
		return m, m.onHelpLink(msg.Dest)
	case preview.BackMsg: // the guide viewer goes back; F7 has no history
		return m, m.onHelpBack()
	case prompt.SubmitMsg:
		m.promptOpen = false
		return m, m.handlePromptSubmit(msg.Value)
	case prompt.CloseMsg:
		m.promptOpen = false
		m.databaseAIAskClosed() // a db_* tool's password prompt: a cancel
		// Group G / Group I / secret store: no-op unless theirs
		m.prPromptClosed() // pr_state.go: back to the thread or create card
		return m, tea.Batch(m.handleClonePromptClose(), m.extOverlayClosed(), m.secretsPromptClosed(), m.aiMCPElicitPromptClosed(), m.databaseImportPromptClosed())
	case secretsUnlockDoneMsg:
		return m, m.onSecretsUnlockDone(msg)
	case secretsMigrateCheckMsg: // secrets_migrate.go
		return m, m.onSecretsMigrateCheck(msg)
	case secretsMigrateDoneMsg:
		return m, m.onSecretsMigrateDone(msg)
	case secretsLockTickMsg: // secrets_lock_timer.go
		return m, m.onSecretsLockTick(msg)
	case secretsChangeCheckMsg: // secrets_passphrase.go
		return m, m.onSecretsChangeCheck(msg)
	case secretsChangeDoneMsg:
		return m, m.onSecretsChangeDone(msg)
	case secretsSwitchCheckMsg: // secrets_switch.go
		return m, m.onSecretsSwitchCheck(msg)
	case secretsSwitchDoneMsg:
		return m, m.onSecretsSwitchDone(msg)
	// ── Group G: background clone (git_clone.go) ──
	case cloneProgressMsg:
		return m, m.handleCloneProgress(msg)
	case cloneDoneMsg:
		return m, m.handleCloneDone(msg)
	// ── end Group G ──
	case search.SelectMsg:
		m.searchOpen = false
		if m.nvim != nil {
			abs := msg.Path
			if !filepath.IsAbs(abs) {
				if cwd, err := m.rootDir(); err == nil {
					abs = filepath.Join(cwd, abs)
				}
			}
			m.ensureEditorWindowCurrent()
			_ = m.nvim.Command(fmt.Sprintf("edit +%d %s", msg.Line, abs))
		}
		m.focus = FocusEditor
		return m, nil
	case search.CloseMsg:
		m.searchOpen = false
		return m, nil
	case findBatchMsg:
		// Streamed Find-in-Files batch (find_results.go). Handled whatever
		// overlay is open so the search keeps flowing in the background.
		return m, m.handleFindBatch(msg)
	case stickyContextMsg:
		needsLayout := (m.stickyContext == "") != (msg.Signature == "")
		m.stickyContext = msg.Signature
		if needsLayout {
			m.applyLayout()
		}
		return m, nil
	case toast.TickMsg:
		var cmd tea.Cmd
		m.toast, cmd = m.toast.Tick(time.Time(msg))
		return m, cmd
	case scrollbarMarkersMsg:
		m.scrollbarMarks = msg.Marks
		m.scrollbarTotalLines = msg.TotalLines
		return m, nil
	case ProblemsMsg:
		return m, m.applyProblemsMsg(msg)
	case CodeActionsMsg:
		return m, m.applyCodeActionsMsg(msg)
	case SymbolPickerMsg:
		return m, m.applySymbolPickerMsg(msg)
	case WorkspaceSymbolPickerMsg:
		return m, m.applyWorkspaceSymbolPickerMsg(msg)
	case BookmarksMsg:
		return m, m.applyBookmarksMsg(msg)
	case ReferencesPickerMsg:
		return m, m.applyReferencesPickerMsg(msg)
	case hoverEmptyMsg:
		var toastCmd tea.Cmd
		m.toast, toastCmd = m.toast.Push(toast.Info, "No hover info")
		return m, toastCmd
	}

	// nvim event stream stays alive even with overlays open.
	if newM, cmd, handled := m.handleNvimMsg(msg); handled {
		return newM, cmd
	}

	if mm, ok := msg.(tea.MouseMsg); ok && m.mouseProbe != nil {
		switch k := m.overlayKind(); {
		case m.previewOpen:
			// A link in the reader takes the click (preview.LinkMsg).
			if l, ok := m.preview.LinkAt(mm.X, mm.Y); ok {
				m.probed("preview:link:" + l.Dest)
			} else {
				m.probed("overlay")
			}
			return m, nil
		case m.searchOpen, m.promptOpen:
			m.probed("overlay")
			return m, nil
		case k == "settings", k == "recents", k == "menu":
			m.probed("overlay:" + k)
			return m, nil
		}
	}
	// Shift+F1 explains the focused item, also over overlays that take
	// every other key (help_contexts.go). In the terminal it reaches the
	// shell unless ContextHelp is in terminal_skip_shell (the default).
	if km, ok := msg.(tea.KeyMsg); ok && m.keys.Match(km) == keymap.ActionContextHelp && (!m.inTerminal || m.skipsShell(km)) {
		return m, m.openContextHelp()
	}
	if m.previewOpen {
		return m.routeToPreview(msg)
	}
	if m.searchOpen {
		return m.routeToSearch(msg)
	}
	if m.promptOpen {
		return m.routeToPrompt(msg)
	}
	if m.confirmOpen {
		return m.routeToConfirm(msg)
	}
	if m.connectOpen {
		return m.routeToConnect(msg)
	}
	if m.addAIOpen {
		return m.routeToAddAI(msg)
	}
	if m.profileFormOpen {
		return m.routeToProfileForm(msg)
	}
	if m.importOpen {
		return m.routeToImport(msg)
	}
	if m.reviewOpen {
		return m.routeToReview(msg)
	}
	if m.nowPageOpen() { // now_tui.go
		return m.routeToNowPage(msg)
	}
	if m.raceOpen() { // agent_race.go
		return m.routeToRace(msg)
	}
	if m.settingsModalOpen {
		return m.routeToSettingsModal(msg)
	}
	if m.pickerOpen {
		return m.routeToPicker(msg)
	}
	if m.recentsOpen {
		return m.routeToRecents(msg)
	}
	if m.menuOpen {
		return m.routeToMenu(msg)
	}
	if m.rebaseCardOpen() { // git_rebase.go
		return m.routeToRebaseCard(msg)
	}
	if m.commitViewShown() {
		if newM, cmd, ok := m.routeToCommitView(msg); ok {
			return newM, cmd
		}
	}
	if m.runsPageShown() {
		if newM, cmd, ok := m.routeToRunsPage(msg); ok {
			return newM, cmd
		}
	}
	if m.wfxPageShown() {
		if newM, cmd, ok := m.routeToWorkflowsPage(msg); ok {
			return newM, cmd
		}
	}
	if m.itermocPageShown() {
		if newM, cmd, ok := m.routeToItermocPage(msg); ok {
			return newM, cmd
		}
	}
	if m.mergeViewShown() { // git_merge_view.go
		if newM, cmd, ok := m.routeToMergeView(msg); ok {
			return newM, cmd
		}
	}
	if m.findOpen {
		return m.routeToFind(msg)
	}
	if m.replaceOpen {
		return m.routeToReplace(msg)
	}
	// Overflow (⋮) menu: keyboard input goes to the menu's own router so
	// arrow keys / Enter / Esc are absorbed; mouse events fall through to
	// handleMouse where click-outside-close runs against the menu rect.
	if m.overflowMenuOpen {
		if _, ok := msg.(tea.KeyMsg); ok {
			return m.routeToOverflowMenu(msg)
		}
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.lastWinResize = time.Now()
		m.applyLayout()
		return m, m.explorer.SchedulePreview()

	case tea.KeyMsg:
		return m.handleKeyWithHints(msg)

	case keyHintTickMsg:
		return m, m.onKeyHintTick(msg)

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case explorer.PreviewMsg:
		var cmd tea.Cmd
		m.explorer, cmd = m.explorer.Update(msg)
		return m, cmd
	case explorer.DirLoadedMsg:
		return m, m.onExplorerDirLoaded(msg)
	case undoExplorerRenameMsg:
		return m, m.undoBulkRename(msg.Serial)
	case explorer.OpenFileMsg:
		if termimg.IsImagePath(msg.Path) {
			return m, m.openImagePreview(msg.Path)
		}
		if !isSupportedFile(msg.Path) {
			var c tea.Cmd
			t, d := unsupportedFileMessage(msg.Path)
			m.toast, c = m.toast.PushDetail(toast.Warn, t, d)
			return m, c
		}
		m.ensureEditorWindowCurrent()
		m.fetchStateSoon()
		if err := m.editor.Open(msg.Path); err != nil {
			m.err = err.Error()
		} else {
			m.err = ""
		}
		// Mouse-clicks from the explorer set KeepFocus=true so the user
		// can keep arrow-navigating the tree while files preview in the
		// editor. Enter / palette open paths default to KeepFocus=false
		// and move focus to the editor as before.
		if !msg.KeepFocus {
			m.focus = FocusEditor
		}
		return m, nil

	case tabbar.SwitchMsg:
		if m.nvim != nil {
			// `:buffer N` loads the buffer into the CURRENT window. If the
			// user clicked an editor tab while focus was inside the
			// integrated terminal, the terminal window IS current — and the
			// editor buffer would land in it, displacing the running shell
			// (and leaving the tab-bar splice rendering across editor cells).
			// Hop to any non-terminal window first.
			m.ensureEditorWindowCurrent()
			m.fetchStateSoon()
			_ = m.nvim.Command(fmt.Sprintf("buffer %d", msg.ID))
		}
		// Also reveal the file in the explorer tree — expand any
		// collapsed ancestor directories so the user can see where the
		// active tab lives.
		for _, b := range m.bufs {
			if b.ID == msg.ID && b.Path != "" {
				m.explorer.RevealPath(b.Path)
				break
			}
		}
		return m, nil

	case tabbar.CloseMsg:
		if m.promptCloseBufferIfDirty(msg.ID) {
			// Dirty path: pushClosed runs from the confirm handler if the
			// user picks Save or Don't Save (not on Cancel).
			return m, nil
		}
		if buf, ok := m.findBuffer(msg.ID); ok {
			m.pushClosed(buf.Path)
		}
		if m.nvim != nil {
			_ = m.nvim.Command(fmt.Sprintf("bdelete %d", msg.ID))
		}
		return m, nil

	case tabbar.TabContextMsg:
		m.openTabMenu(msg.ID, msg.X, msg.Y)
		return m, nil

	case ErrMsg:
		m.err = msg.Err.Error()
		return m, nil

	case ToastMsg:
		// Generic toast plumbing for background commands (tea.ExecProcess
		// callbacks and similar) that can't directly mutate the model.
		var c tea.Cmd
		if msg.Body != "" {
			m.toast, c = m.toast.PushDetail(msg.Level, msg.Title, msg.Body)
		} else {
			m.toast, c = m.toast.Push(msg.Level, msg.Title)
		}
		return m, c
	}

	return m, nil
}

func (m Model) handleNvimMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case nvim.ReadyMsg:
		m.nvimAttached = true
		m.applyLayout()
		// Persisted settings (auto_save, word_wrap, show_hidden, tab_size)
		// apply before the session restore so reopened buffers inherit them.
		m.applyStartupSettings()
		// Restore previous session: re-open every file that was open last
		// time and re-expand the explorer tree to its previous state.
		// Multi-root: load any persisted extra roots BEFORE applying the
		// expanded-dirs set, so an expansion path that lives under an extra
		// root is found and reopened too.
		rootsCmd := m.loadAndApplyWorkspaceRoots()
		sess := loadSession()
		if len(sess.ExpandedDirs) > 0 {
			m.explorer.ExpandPaths(sess.ExpandedDirs)
		}
		if len(sess.OpenFiles) > 0 && m.nvim != nil {
			// Restore every file in ONE Lua call (see sessionRestoreLua).
			_ = m.nvim.ExecLua(sessionRestoreLua(sess.OpenFiles, sess.ActivePath, sess.Cursors))
		}
		// Also reveal every restored file in the tree so the explorer
		// expands to show all of them — even ones the user originally
		// opened via Ctrl+P (which doesn't trigger a tree expansion).
		// The active file is revealed last so its row ends up as cursor.
		for _, p := range sess.OpenFiles {
			if p != sess.ActivePath {
				m.explorer.RevealPath(p)
			}
		}
		if sess.ActivePath != "" {
			m.explorer.RevealPath(sess.ActivePath)
		}
		m.openStartFile() // `termocode <file>` (start_file.go)
		// Persist the freshly-expanded set so a subsequent restart sees
		// the same tree shape even if no further user interaction happens.
		m.persistExplorerState()
		termCmd := m.restoreTerminalsAtStart(sess) // terminal_restore.go
		// Group I: load extensions after the built-in Lua. Plugins not
		// downloaded yet are cloned in the background (plugins.go).
		cmds := append([]tea.Cmd{m.extLoadCmd(false), m.keymapProblemsToast(), m.startHotExit(), m.crashCardCmd(), m.syncMCPServe(), m.syncWebHub(), termCmd, rootsCmd}, pluginBootstrapCmds()...)
		_ = m.nvim.ExecLua(`vim.api.nvim_create_autocmd('BufWritePost', { callback = function(ev)
  if _G.termocode_notify then _G.termocode_notify('termocode_profiles_saved', ev.file) end
end })`)
		m.startLocalHistory()  // GITX-35 (gitx_local_history.go)
		m.refreshOpenPalette() // opened before ready: rows may be stale
		return m, tea.Batch(cmds...), true
	case hotExitFoundMsg:
		// Another dialog open: wait until it closes (Update shows it).
		m.hotExitWaiting = append(m.hotExitWaiting, msg.backups...)
		m.showWaitingHotExit()
		return m, nil, true
	case pluginClonedMsg:
		return m, m.onPluginCloned(msg), true
	case nvim.RedrawMsg:
		// Watch for mode_change events so we can update the hardware
		// cursor shape (DECSCUSR) in View(). Events arrive as
		// ["mode_change", [name, idx], ...].
		for _, ev := range msg.Events {
			if len(ev) < 2 {
				continue
			}
			if name, _ := ev[0].(string); name == "mode_change" {
				if last, ok := ev[len(ev)-1].([]any); ok && len(last) >= 1 {
					if mode, ok := last[0].(string); ok {
						m.editorMode = mode
					}
				}
			}
		}
		m.editor.ApplyRedraw(msg.Events)
		// nvim has drawn the split at the dragged height: the bar may
		// follow now.
		m.terminalBarHeld = false
		if m.nvim != nil {
			cmds := []tea.Cmd{m.nvim.Next()}
			// Throttle FetchState. RedrawMsg fires per nvim event batch
			// (every grid_line / grid_scroll / etc.) — at ~60fps during
			// scroll that's a Lua roundtrip every 16ms. Coalesce to 100ms.
			// A redraw inside the window schedules one trailing fetch, so
			// the last change of a burst (a file opened right after
			// another) still reaches the tab bar, status bar and welcome
			// check when nvim then goes quiet.
			now := time.Now()
			fetchNow, delay := stateFetchPlan(now, m.stateLastFetch, m.stateFetchPending)
			if fetchNow {
				m.stateLastFetch = now
				cmds = append(cmds, m.fetchStateCmd())
			} else if delay > 0 {
				m.stateFetchPending = true
				cmds = append(cmds, tea.Tick(delay, func(time.Time) tea.Msg { return stateFetchDueMsg{} }))
			}
			return m, tea.Batch(cmds...), true
		}
		return m, nil, true
	case stateFetchBusyMsg:
		if m.stateFetchPending || m.nvim == nil {
			return m, nil, true
		}
		m.stateFetchPending = true
		return m, tea.Tick(stateThrottle, func(time.Time) tea.Msg { return stateFetchDueMsg{} }), true
	case stateFetchDueMsg:
		m.stateFetchPending = false
		if m.nvim == nil {
			return m, nil, true
		}
		m.stateLastFetch = time.Now()
		return m, m.fetchStateCmd(), true
	case StateMsg:
		// Recents: push to disk only when the active path actually changes.
		if msg.Path != "" && msg.Path != m.lastRecordedPath {
			m.lastRecordedPath = msg.Path
			pushRecent(msg.Path)
		}
		// Clear the cached preferred-action hint when the cursor moves
		// off the line it was pinned to — the diagnostic that drove the
		// hint almost certainly doesn't apply at the new line.
		if m.preferredCodeAction != nil && msg.CursorLine != m.preferredCodeActionLine {
			m.preferredCodeAction = nil
		}
		m.cursorLine = msg.CursorLine
		m.cursorCol = msg.CursorCol
		m.indentLabel = msg.Indent
		// File-watcher toast: surface "Reloaded <basename>" the first time
		// we see a new reload-seq value so each external mutation fires
		// exactly one toast (subsequent StateMsgs with the same seq pass
		// through silently).
		var reloadToastCmd tea.Cmd
		if msg.LastReloadSeq > m.lastReloadSeq && msg.LastReloadPath != "" {
			m.lastReloadSeq = msg.LastReloadSeq
			m.toast, reloadToastCmd = m.toast.PushDetail(toast.Info, "Reloaded", filepath.Base(msg.LastReloadPath))
		} else if msg.LastReloadSeq > m.lastReloadSeq {
			// Counter bumped but path was empty — still advance our cursor
			// so we don't repeatedly try to surface the missing event.
			m.lastReloadSeq = msg.LastReloadSeq
		}
		sessCmd := m.persistStateSession(msg)
		m.editor.SetMeta(msg.Path, msg.Dirty, msg.Lang)
		sessCmd = tea.Batch(sessCmd, m.onGitBlameState()) // git_blame_view.go: follow the cursor and the file
		// LSP installer: status-bar chip + one-time missing-server toast.
		m.setLSPClients(msg.LSPClients)
		lspSuggestCmd := tea.Batch(m.maybeSuggestLanguageServer(msg.Lang), m.maybeSuggestDevContainerTools(workspaceRoot()))
		m.editor.SetDiagnostics(msg.Errors, msg.Warnings)
		m.bufs = toNvimBufs(msg.Bufs)
		m.activeBuf = msg.Active
		// Move pinned buffers to the front before handing the list to the
		// tab bar so the rendering order matches the pinned-set state.
		m.tabs.SetBuffers(m.reorderPinned(m.titledBufs(m.bufs)), msg.Active)
		// Track the side-by-side diff view straight from nvim's window state
		// so it self-corrects when the user opens/closes the diff.
		m.gitDiffActive = msg.Diff
		// Refresh layout-extension state: breadcrumbs from path, sticky
		// context from the enclosing function/class signature. Only the
		// breadcrumbs change on every state msg; sticky context is fetched
		// lazily and populated by maybeRefreshStickyContext below.
		m.refreshBreadcrumbs(msg.Path)
		// Reconcile integrated-terminal state with nvim: detects the
		// case where the shell exited on its own (Ctrl+D / `exit`) and
		// nvim's on_exit closed the buffer — we need to clear m.termOpen
		// so the chrome (header / status bar / palette wording) reflects
		// reality without waiting for the user to toggle. Refresh the
		// header's cwd echo from b:term_title (set by OSC 7-emitting
		// shells) on the same cadence — the throttle inside the helper
		// makes the per-frame cost negligible.
		if m.syncTerminalState() {
			m.applyLayout()
		}
		m.refreshTerminalCwd()
		m.reconcileTerminalPanes() // terminal_split.go: windows follow the active tab
		m.observeTerminals()       // terminal_restore.go: saved when they change
		// Recompute the "user is actively typing into the integrated
		// terminal" flag. handleGlobalKey reads this to decide whether
		// to pass through terminal-meaningful shortcuts (Ctrl+C as
		// SIGINT, Tab for completion, Ctrl+R for history, …) to the
		// PTY instead of running termocode's keymap. The check requires
		// BOTH the current window being our terminal split AND mode == 't'
		// (terminal-insert) — Terminal-Normal mode (`nt`, e.g. after a
		// click that drops out of insert) should still let termocode
		// handle keys until the ModeChanged *:nt autocmd in model.go
		// re-enters terminal-insert. Cleared whenever the panel closes
		// or the user moves focus to an editor window.
		m.inPaneWin = m.termOpen && m.terminalWinID > 0 &&
			m.panelActive == panelKindTerminal &&
			m.syncPaneFocus(msg.CurrentWin)
		m.inTerminal = m.inPaneWin && msg.Mode == "t"
		return m, tea.Batch(m.maybeRefreshStickyContext(), m.maybeRefreshScrollbarMarkers(), reloadToastCmd, lspSuggestCmd, sessCmd), true
	case sessionIdleMsg:
		m.sess.flushIdle(msg.gen)
		return m, nil, true
	case layoutHintClearMsg:
		if msg.gen == m.layoutHintGen {
			m.layoutHint = ""
		}
		return m, nil, true
	case gitAutoRefreshMsg:
		// Background poll: refresh git state and reschedule the next tick. The
		// GitMsg handler only re-clamps the cursor, so this never disturbs the
		// user's section-collapse state, selection, or the commit message box.
		// In the background: poll less often. The idle wait
		// (git_poll_idle.go) already does that when it runs.
		if m.termBlurred && !m.gitIdleGated() && m.gitBlurredSkips < gitBlurredEvery-1 {
			m.gitBlurredSkips++
			return m, m.gitAutoRefreshTick(), true
		}
		m.gitBlurredSkips = 0
		return m, tea.Batch(m.pollGitCmd(), m.gitAutoRefreshTick(), m.gitxAutoFetchPoll()), true // GITX-12: auto fetch rides on the poll
	case gitAIReplyMsg: // git_ai_helpers.go
		return m, m.onGitAIReply(msg), true
	case GitMsg:
		prev := m.gitBranch
		m.applyGitSnapshot(msg)
		m.syncCommitEditFile() // git_commit_msg.go: a saved message file
		m.syncPRBodyFile()     // pr_edit_body.go: a saved PR description
		m.gitBlameInit()
		return m, tea.Batch(m.ciOnGitSnapshot(prev), m.webTreeRefresh(), m.gitBlameRefreshCmd(false), m.gitReposScanCmd()), true // blame: again when HEAD or the file changed (gitBlameKey)
	case gitBlameLoadedMsg: // git_blame_view.go
		m.onGitBlameLoaded(msg)
		return m, nil, true
	case gitRevisionReadyMsg:
		return m, m.openGitRevision(msg), true // G-CI: a new branch or a push; web tree badges
	case gitOlderMsg:
		m.onGitOlder(msg)
		return m, nil, true
	case gitReposMsg: // gitx_multirepo.go
		return m, m.onGitRepos(msg), true
	case nvim.ErrMsg:
		m.err = msg.Err.Error()
		return m, nil, true
	case nvim.ExitedMsg:
		return m, m.onNvimExited(msg), true
	case nvim.PromptMsg:
		// nvim showed a blocking prompt (an error from a key, for example
		// "E433: No tags file") and the client answered it. Show the
		// message as a toast instead.
		var cmd tea.Cmd
		if m.nvim != nil {
			text, _ := m.nvim.EvalLuaString(`local s = vim.trim(vim.fn.execute('messages')); return s:match('[^\n]*$') or ''`)
			if text = strings.TrimSpace(text); text != "" {
				m.toast, cmd = m.toast.Push(nvimPromptToast(text))
			}
			cmd = tea.Batch(m.nvim.Next(), cmd)
		}
		return m, cmd, true

	// ── nvim → Go event channel (notify.go) ──
	case nvim.NotifyMsg:
		return m.onNvimNotify(msg)
	case OutputMsg:
		// Output panel append from a tea.Cmd (output.go). Lives here so it
		// works with overlays open, like the nvim stream.
		m.output.Append(msg.Channel, msg.Lines...)
		return m, nil, true
	case applyMsg: // Group C — background results (problems_panel.go)
		return m.onApplyMsg(msg)
	// ── Group E: test runner stream (test_runner.go). Handled here so the
	// stream keeps draining while an overlay is open. ──
	case testsDiscoveredMsg:
		return m, m.applyTestsDiscovered(msg), true
	case testLinesMsg:
		return m, m.applyTestLines(msg), true
	case testDoneMsg:
		return m, m.finishTestRun(msg), true
	}
	return m, nil, false
}

// onNvimNotify and onApplyMsg pass &m to code that keeps the pointer, so
// their m lives on the heap. Kept out of handleNvimMsg, which every
// message goes through, so only these messages pay for that copy.
func (m Model) onNvimNotify(msg nvim.NotifyMsg) (Model, tea.Cmd, bool) {
	cmd := m.dispatchNotify(msg)
	if m.nvim != nil {
		// Re-arm the stream, same as RedrawMsg.
		cmd = tea.Batch(m.nvim.Next(), cmd)
	}
	return m, cmd, true
}

func (m Model) onApplyMsg(msg applyMsg) (Model, tea.Cmd, bool) {
	return m, msg(&m), true
}

func (m Model) routeToPicker(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		m.picker.SetSize(m.w, m.h)
		return m, nil
	case tea.MouseMsg:
		if m.mouseProbe != nil {
			if idx, ok := m.picker.RowAt(msg.X, msg.Y); ok {
				m.probed("picker:row:" + itoa(idx))
			} else {
				m.probed("picker")
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.picker, cmd = m.picker.HandleMouse(msg.X, msg.Y, msg.Action, msg.Button)
		m.previewThemeUnderCursor()
		return m, cmd
	}
	if k, ok := msg.(tea.KeyMsg); ok {
		if c, ok := m.httpPickerKey(k); ok { // HTTP history / saved keys
			return m, c
		}
		if c, ok := m.mcpServeStatusKey(k); ok { // "?" on the MCP server status screen
			return m, c
		}
		if c, ok := m.agentSessionsPickerKey(k); ok { // "/" in Agent: Sessions… (agent_sessions_search.go)
			return m, c
		}
	}
	var cmd tea.Cmd
	m.picker, cmd = m.picker.Update(msg)
	m.previewThemeUnderCursor()
	return m, cmd
}

// routeToRecents is the recents-modal twin of routeToPicker. Mouse
// events are routed to the modal's HandleMouse for click-to-select and
// wheel-to-scroll; keyboard events go through Update() like any other
// component.
func (m Model) routeToRecents(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		m.recents.SetSize(m.w, m.h)
		return m, nil
	case tea.MouseMsg:
		var cmd tea.Cmd
		m.recents, cmd = m.recents.HandleMouse(msg.X, msg.Y, msg.Action, msg.Button)
		return m, cmd
	}
	var cmd tea.Cmd
	m.recents, cmd = m.recents.Update(msg)
	return m, cmd
}

// routeToSettingsModal feeds events to the dedicated Settings overlay. The
// modal only consumes keys (no fuzzy search, no mouse navigation yet); window
// resize updates its remembered geometry so Box() lays out correctly.
func (m Model) routeToSettingsModal(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		m.settingsModal.SetSize(m.w, m.h)
		return m, nil
	case tea.MouseMsg:
		var cmd tea.Cmd
		m.settingsModal, cmd = m.settingsModal.HandleMouse(msg.X, msg.Y, msg.Action, msg.Button)
		return m, cmd
	}
	var cmd tea.Cmd
	m.settingsModal, cmd = m.settingsModal.Update(msg)
	return m, cmd
}

func (m Model) routeToMenu(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		m.menu.SetScreenSize(m.w, m.h)
		return m, nil
	}
	var cmd tea.Cmd
	m.menu, cmd = m.menu.Update(msg)
	return m, cmd
}

func (m Model) routeToSearch(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		m.search.SetSize(m.w, m.h)
		return m, nil
	case tea.MouseMsg:
		// Clicks toggle Aa / ab / .* and focus the filter fields.
		var cmd tea.Cmd
		m.search, cmd = m.search.HandleMouse(msg.X, msg.Y, msg.Action, msg.Button)
		return m, cmd
	}
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	return m, cmd
}

func (m Model) routeToPrompt(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		m.prompt.SetSize(m.w, m.h)
		return m, nil
	case tea.MouseMsg:
		// The footer hints are buttons (Enter submit, Esc cancel).
		var cmd tea.Cmd
		m.prompt, cmd = m.prompt.HandleMouse(msg.X, msg.Y, msg.Action, msg.Button)
		return m, cmd
	}
	var cmd tea.Cmd
	m.prompt, cmd = m.prompt.Update(msg)
	return m, cmd
}

func (m Model) routeToPreview(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		m.preview.SetSize(m.w, m.h)
		return m, nil
	}
	var cmd tea.Cmd
	m.preview, cmd = m.preview.Update(msg)
	return m, cmd
}

func (m Model) routeToConfirm(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		m.confirm.SetSize(m.w, m.h)
		return m, nil
	case tea.MouseMsg:
		// Click on a Yes / No / Cancel button activates it. Clicks
		// elsewhere (inside or outside the modal) are silently
		// swallowed — destructive prompts must not be dismissed by a
		// stray click; the user has to use Esc or pick a button.
		if m.mouseProbe != nil {
			if id := m.confirm.ButtonAt(msg.X, msg.Y); id != "" {
				m.probed("confirm:" + id)
			} else {
				m.probed("confirm")
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.confirm, cmd, _ = m.confirm.HandleMouse(msg.X, msg.Y, msg.Action, msg.Button)
		return m, cmd
	}
	var cmd tea.Cmd
	m.confirm, cmd = m.confirm.Update(msg)
	return m, cmd
}

func (m Model) routeToFind(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		return m, nil
	case tea.MouseMsg:
		// Forward through the global mouse dispatcher: it owns the find-bar
		// hit-test (the ↑ / ↓ / × glyph buttons) and falls through to the
		// rest of the UI for clicks outside the panel, so the user can
		// still hit tabs / explorer without dismissing the bar first.
		return m.handleMouse(msg)
	case tea.KeyMsg:
		// A few editor-wide keys still work while typing in the bar, as in
		// VS Code: save, Ctrl+F / Ctrl+H (collapse / expand the Replace
		// row) and the palette / quick open. The bar would swallow them.
		switch m.keys.Match(msg) {
		case keymap.ActionSave, keymap.ActionFind, keymap.ActionReplaceInFile,
			keymap.ActionCommandPalette, keymap.ActionQuickOpen:
			return m.handleGlobalKey(msg)
		}
	}
	var cmd tea.Cmd
	m.find, cmd = m.find.Update(msg)
	return m, cmd
}

func (m Model) routeToReplace(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.applyLayout()
		return m, nil
	case tea.MouseMsg:
		_ = msg
		return m, nil
	}
	var cmd tea.Cmd
	m.replace, cmd = m.replace.Update(msg)
	return m, cmd
}

// vimReplaceEscape escapes characters that are special inside the replacement
// half of a `:s` command (the right side of the second slash).
func vimReplaceEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '/', '&', '~':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString("\\r")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// findbarPattern builds an nvim search/substitute LHS pattern from `find`,
// honoring the findbar's case / word / regex toggles. applySearch uses it
// too, so :s and the @/ search register agree. Regex mode takes
// JavaScript syntax (see jsRegexToVim).
func (m *Model) findbarPattern(find string) string {
	var pat string
	switch {
	case m.find.UseRegex() && m.find.WholeWord():
		// The group keeps an alternation (a|b) inside the word anchors.
		pat = `\<\v%(` + strings.TrimPrefix(jsRegexToVim(find), `\v`) + `)\m\>`
	case m.find.UseRegex():
		pat = jsRegexToVim(find)
	default:
		// \V: every character is literal except \; / is escaped for the
		// :s delimiter.
		pat = `\V` + strings.ReplaceAll(strings.ReplaceAll(find, `\`, `\\`), `/`, `\/`)
		if m.find.WholeWord() {
			pat = `\<` + pat + `\m\>`
		}
	}
	if m.find.CaseSensitive() {
		return `\C` + pat
	}
	return `\c` + pat
}

// findbarReplacement escapes the Replace input for the right side of :s.
// In regex mode $1 / $& / \n work as in VS Code.
func (m *Model) findbarReplacement(replace string) string {
	if m.find.UseRegex() {
		return jsReplaceToVim(replace)
	}
	return vimReplaceEscape(replace)
}

// applyReplaceNext replaces the match under the cursor — or, when the
// cursor is not on one, the next match after it (wrapping) — with
// `replace`, then moves the cursor to the following match, as VS Code's
// "Replace" does: repeated Enter walks through the file one match at a
// time. Honors the findbar toggles (case / whole-word / regex).
func (m *Model) applyReplaceNext(find, replace string) {
	if m.nvim == nil || find == "" {
		return
	}
	_ = m.nvim.ExecLuaArgs(replaceNextLua, m.findbarPattern(find), m.findbarReplacement(replace))
}

// replaceNextLua does one replace-and-advance (see applyReplaceNext). The
// cursor is put right after the inserted text before it looks for the
// next match, so a replacement that contains the query ("cat" → "cats")
// is not matched again in place.
const replaceNextLua = `local pat, rep = ...
vim.fn.setreg('/', pat)
vim.o.hlsearch = true
local s = vim.fn.searchpos(pat, 'cw')
if s[1] == 0 then return end
local e = vim.fn.searchpos(pat, 'cenW')
local l0 = #vim.fn.getline(s[1])
vim.cmd('silent! keeppatterns s/\\%#' .. pat .. '/' .. rep .. '/')
local after = s[2] - 1
if e[1] == s[1] then
  after = e[2] + (#vim.fn.getline(s[1]) - l0)
end
pcall(vim.api.nvim_win_set_cursor, 0, { s[1], math.max(after, 0) })
vim.fn.searchpos(pat, 'cw')`

// applyReplaceAll runs `:%s/pat/repl/g` on the current buffer. Empty `find`
// is a no-op so we don't accidentally drop the buffer's contents. Honors
// the findbar toggles when constructing the pattern.
func (m *Model) applyReplaceAll(find, replace string) {
	if m.nvim == nil || find == "" {
		return
	}
	pat := m.findbarPattern(find)
	rep := m.findbarReplacement(replace)
	_ = m.nvim.Command(fmt.Sprintf("silent! %%s/%s/%s/g", pat, rep))
}

func (m *Model) applySearch(q string) {
	if m.nvim == nil {
		return
	}
	if q == "" {
		_ = m.nvim.Command("nohlsearch")
		// Empty input means "no active search" — clear the indicator so
		// the slot renders blank rather than continuing to show a stale
		// "3/12" from the previous query.
		m.find.SetMatchCount("")
		return
	}
	pattern := m.findbarPattern(q)
	escaped := strings.ReplaceAll(pattern, "'", "''")
	_ = m.nvim.Command(fmt.Sprintf("silent! let @/ = '%s' | set hlsearch", escaped))
	m.findApplied = pattern
	m.find.SetMatchCount(m.fetchMatchCount())
}

// syncFindQuery searches the find bar's query now when its search has
// not been applied yet.
func (m *Model) syncFindQuery() {
	if q := m.find.Query(); m.findOpen && q != "" && m.findbarPattern(q) != m.findApplied {
		m.applySearch(q)
	}
}

// getNvimSelection returns the current visual selection (text only) when
// the buffer is in v / V / Ctrl-V mode, with newlines collapsed to spaces
// so the find input stays single-line. Returns "" when there's no
// selection or nvim isn't attached. The unnamed register is restored so
// this snoop doesn't clobber the user's last yank.
func (m *Model) getNvimSelection() string {
	if m.nvim == nil {
		return ""
	}
	s, err := m.nvim.EvalLuaString(`
local mode = vim.fn.mode()
if mode ~= 'v' and mode ~= 'V' and mode ~= '\22' then
  return ''
end
local saved = vim.fn.getreg('"')
local savedType = vim.fn.getregtype('"')
vim.cmd('noautocmd silent normal! y')
local sel = vim.fn.getreg('"')
vim.fn.setreg('"', saved, savedType)
sel = sel:gsub('\n', ' ')
sel = sel:gsub('^%s+', ''):gsub('%s+$', '')
return sel
`)
	if err != nil {
		return ""
	}
	return s
}

// fetchMatchCount runs vim.fn.searchcount() against the active search
// pattern and returns either "N/M" (current of total), "0" (no matches),
// or "" (nvim unavailable / Lua error). Synchronous: capped at 50 ms in
// Lua so a pathological regex on a huge buffer can't lag the UI loop.
func (m *Model) fetchMatchCount() string {
	if m.nvim == nil {
		return ""
	}
	out, err := m.nvim.EvalLuaString(`
		local ok, sc = pcall(vim.fn.searchcount, { maxcount = 9999, timeout = 50 })
		if not ok or type(sc) ~= 'table' then return '' end
		if (sc.total or 0) == 0 then return '0' end
		return tostring(sc.current or 0) .. '/' .. tostring(sc.total)
	`)
	if err != nil {
		return ""
	}
	return out
}

func toNvimBufs(in []nvimBuffer) []nvim.BufferInfo {
	out := make([]nvim.BufferInfo, len(in))
	for i, b := range in {
		out[i] = nvim.BufferInfo{
			ID:       b.ID,
			Path:     b.Path,
			Modified: b.Modified,
			Filetype: b.Filetype,
		}
	}
	return out
}

// stateThrottle is the shortest gap between two editor-state fetches.
const stateThrottle = 100 * time.Millisecond

// stateFetchDueMsg runs the trailing state fetch for throttled redraws.
type stateFetchDueMsg struct{}

// stateFetchBusyMsg: a state fetch was dropped because another was still
// running. That one may have read nvim before the latest change (a jump
// from the Problems panel), so one more fetch is scheduled.
type stateFetchBusyMsg struct{}

// stateFetchPlan decides what a redraw at now does: fetch the editor
// state now (the last fetch is older than stateThrottle), or schedule one
// trailing fetch after delay (none when one is already pending).
// fetchStateSoon makes the next redraw fetch the state at once, past the
// throttle: after a file opens, the tab bar and status bar should not
// wait up to stateThrottle for the trailing fetch.
func (m *Model) fetchStateSoon() { m.stateLastFetch = time.Time{} }

func stateFetchPlan(now, last time.Time, pending bool) (fetchNow bool, delay time.Duration) {
	since := now.Sub(last)
	if since >= stateThrottle {
		return true, 0
	}
	if pending {
		return false, 0
	}
	return false, stateThrottle - since
}

func (m Model) fetchStateCmd() tea.Cmd {
	if m.nvim == nil {
		return nil
	}
	c := m.nvim
	return func() tea.Msg {
		s, err := c.FetchState()
		if nvim.IsFetchBusy(err) {
			return stateFetchBusyMsg{}
		}
		if err != nil {
			return nil
		}
		bufs := make([]nvimBuffer, len(s.Buffers))
		for i, b := range s.Buffers {
			bufs[i] = nvimBuffer{ID: b.ID, Path: b.Path, Modified: b.Modified, Filetype: b.Filetype}
		}
		return StateMsg{
			Path:           s.Path,
			Dirty:          s.Dirty,
			Lang:           s.Lang,
			Bufs:           bufs,
			Active:         s.Active,
			Errors:         s.Errors,
			Warnings:       s.Warnings,
			CursorLine:     s.CursorLine,
			CursorCol:      s.CursorCol,
			Cursors:        s.Cursors,
			LastReloadPath: s.LastReloadPath,
			LastReloadSeq:  s.LastReloadSeq,
			CurrentWin:     s.CurrentWin,
			Mode:           s.Mode,
			Diff:           s.Diff,
			LSPClients:     s.LSPClients,
			Indent:         s.Indent,
		}
	}
}

func (m Model) handleGlobalKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	// No key is logged: errors.log is opened on the UI goroutine, and
	// what the user types (a password in a terminal tab) must not reach
	// the disk (PERF-2).
	// Any key ends a wheel scroll of the terminal scrollback; a key meant
	// for the shell then goes to the prompt (terminal_scroll.go).
	m.endTerminalScroll()
	if m.exitedPaneKey(msg) { // terminal_split.go: Enter restarts, x closes
		return m, nil
	}
	if m.restoreHintKey(msg) { // terminal_restore.go: a restored pane's note
		return m, nil
	}

	// Terminal pass-through: when the user is actively typing into the
	// integrated terminal (current nvim window IS our terminal split AND
	// nvim is in terminal-insert mode), shell-meaningful shortcuts MUST
	// reach the PTY instead of being claimed by termocode's keymap.
	// Without this, Ctrl+C inside the terminal triggers ActionCopy
	// instead of sending SIGINT to the running command, which breaks
	// every shell convention.
	//
	// We don't call nvim_input ourselves here — instead we route the
	// key through the editor model. The editor's translateKey pipeline
	// (internal/editor/keys.go) already maps Ctrl+letter, Tab,
	// Backspace, arrows, etc. to the right nvim_input keycodes, and
	// nvim's terminal-insert mode forwards them to the PTY. This keeps
	// us out of the business of duplicating that translation.
	//
	// We bypass dispatchToFocus on purpose: when m.inTerminal == true
	// the active nvim window IS the terminal split (regardless of what
	// m.focus, the termocode-side editor-vs-explorer flag, says), so
	// any nvim_input call lands in the PTY. Routing through the editor
	// model directly avoids an edge case where m.focus == FocusExplorer
	// would otherwise route the key into the explorer's keymap.
	//
	// shouldPassToTerminal explicitly excludes panel-management chords
	// (Ctrl+T, Ctrl+`, Ctrl+Shift+`, …) so the user can still toggle /
	// switch / close the panel from inside it. See shell.go for the
	// full pass-through set.

	// Terminal-emulator-style clipboard chords. Most host terminals bind
	// Ctrl+Shift+C to copy and Ctrl+Shift+V to paste; users expect the
	// SAME chords to behave that way inside termocode's integrated
	// terminal too. The shell itself ignores these (Ctrl+Shift+* are
	// emulator-level keystrokes), so we implement them at the termocode
	// layer when the terminal pane is the focus.
	//
	// This gate runs BEFORE the shouldPassToTerminal block on purpose:
	//   - Ctrl+Shift+V/C are intentionally NOT in the pass-through set
	//     (they wouldn't reach the shell as raw keystrokes anyway).
	//   - When inTerminal == false, this falls through to the normal
	//     keymap dispatch, where Ctrl+Shift+V is bound to the clipboard-
	//     history picker (ActionClipboardHistory) and Ctrl+Shift+C is
	//     unbound — the editor's regular Copy stays on plain Ctrl+C.
	if m.inTerminal {
		switch msg.String() {
		case "ctrl+shift+v":
			m.terminalPasteFromClipboard()
			return m, m.aiTermNoteUserKey() // pasting is typing: it takes the tab over from the AI
		case "ctrl+shift+c":
			lines := m.terminalCopyToClipboard()
			if lines <= 0 {
				return m, nil
			}
			label := fmt.Sprintf("Copied %d lines from terminal", lines)
			if lines == 1 {
				label = "Copied 1 line from terminal"
			}
			var toastCmd tea.Cmd
			m.toast, toastCmd = m.toast.Push(toast.Info, label)
			return m, toastCmd
		}
	}

	if m.inTerminal && shouldPassToTerminal(msg) && !m.skipsShell(msg) {
		driveCmd := m.aiTermNoteUserKey() // typing in a tab the AI drives takes it over (CMP-67)
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, tea.Batch(cmd, driveCmd)
	}

	// Bottom panel: a focused non-terminal tab (Output, Problems, …) gets
	// first pick of keys; unclaimed keys fall through (panel.go).
	if m.panelFocused {
		if cmd, handled := m.routePanelKey(msg); handled {
			return m, cmd
		}
	}
	// Group A: the focused AI chat panel gets keys before the keymap.
	if cmd, handled := m.routeAIPanelKey(msg); handled {
		return m, cmd
	}

	// Welcome-screen keyboard navigation: when the start page is
	// rendered (no buffer, no terminal panel) we let arrow keys / Tab
	// move the Quick Actions cursor and Enter dispatch the focused
	// card. Falls through to normal handling otherwise. Not while the
	// Source Control panel has the focus: its list and commit box need
	// the arrows, Tab and Enter. The Services and Databases trees also own
	// their navigation keys when focused.
	if m.welcomeShowing() && !(m.focus == FocusExplorer && (m.activity.Active() == activity.ViewFiles || m.activity.Active() == activity.ViewGit || m.activity.Active() == activity.ViewServices || m.activity.Active() == activity.ViewDatabases || m.activity.Active() == activity.ViewItermoc || m.activity.Active() == activity.ViewRuns || m.activity.Active() == activity.ViewWorkflows || m.activity.Active() == activity.ViewKubernetes || m.activity.Active() == activity.ViewWorktrees)) {
		if newM, cmd, handled := m.handleWelcomeKey(msg); handled {
			return newM, cmd
		}
	}
	// Inline preferred-action hint dismissal: any keystroke (other than
	// the one that applies the preferred action) clears the cached hint,
	// so it doesn't linger as the user moves around or types. The apply
	// branch reads m.preferredCodeAction BEFORE this clear runs (we
	// detect that case below via matchedAction == ActionApplyPreferred...).
	// When the Source Control commit box has keyboard focus it behaves like a
	// text input: every key edits it (Enter commits, Esc/Tab blur). Route here
	// BEFORE the global keymap so typed letters aren't claimed as shortcuts.
	if m.gitCommitFocused && m.focus == FocusExplorer && m.activity.Active() == activity.ViewGit {
		newM, cmd, _ := m.handleGitCommitKey(msg)
		return newM, cmd
	}

	// Group I: keymap.json "ext:<id>" bindings run extension commands.
	if id, ok := m.extKeyCommand(msg.String()); ok {
		return m, m.runExtCommand(id)
	}

	matchedAction := m.keys.Match(msg)
	if matchedAction == keymap.ActionHTTPSend && msg.String() == "ctrl+enter" && !m.sendKeyBuffer() {
		matchedAction = keymap.ActionNone // Ctrl+Enter stays the editor's key elsewhere
	}
	if id, ok := m.featureOfAction(matchedAction); ok && !featureOn(id) { // features.go: an off part's key
		return m, m.featureOffToast(id)
	}
	if m.preferredCodeAction != nil && matchedAction != keymap.ActionApplyPreferredCodeAction {
		m.preferredCodeAction = nil
	}
	switch matchedAction {
	case keymap.ActionQuit:
		return m, m.quit()
	case keymap.ActionSave:
		return m, m.saveActiveFile() // save_conflict.go: asks when the file changed on disk
	case keymap.ActionSaveAll:
		return m, tea.Batch(fetchGitCmd(), m.saveAll())
	case keymap.ActionToggleExplorer:
		m.showExp = !m.showExp
		m.applyLayout()
		return m, nil
	case keymap.ActionFocusSwap:
		if m.aiFocusSwap() { // Group A: AI panel joins the F6 cycle
			return m, nil
		}
		if m.focus == FocusExplorer {
			m.focus = FocusEditor
		} else {
			m.focus = FocusExplorer
		}
		return m, nil
	case keymap.ActionFocusExplorer:
		m.focus = FocusExplorer
		return m, nil
	case keymap.ActionFocusEditor:
		m.focus = FocusEditor
		return m, nil
	case keymap.ActionOpenShell:
		return m, openShellCmd()
	case keymap.ActionToggleTerminal:
		m.toggleTerminalPanel()
		m.applyLayout()
		// terminal-insert mode is started by the Lua chunk's
		// vim.schedule(startinsert). Don't double-fire from Go — the
		// extra 'i' lands as literal `i` in the shell once the first
		// startinsert succeeds (visible as `#ii` at the prompt).
		return m, nil
	case keymap.ActionTerminalSplitRight, keymap.ActionTerminalSplitDown,
		keymap.ActionTerminalFocusPrevPane, keymap.ActionTerminalFocusNextPane:
		// Terminal splits (terminal_split.go) share the palette commands.
		id := map[keymap.Action]string{
			keymap.ActionTerminalSplitRight:    "terminal-split-right",
			keymap.ActionTerminalSplitDown:     "terminal-split-down",
			keymap.ActionTerminalFocusPrevPane: "terminal-focus-prev-pane",
			keymap.ActionTerminalFocusNextPane: "terminal-focus-next-pane",
		}[matchedAction]
		cmd, _ := m.runTermPaneAction(id)
		return m, cmd
	case keymap.ActionTerminalNewTab:
		m.newTerminalTab()
		m.applyLayout()
		m.resizeTerminalSplit()
		return m, nil
	case keymap.ActionTerminalCloseTab:
		// Only act when the panel is open — fall through to the default
		// binding's no-op otherwise so other handlers can claim the chord
		// (e.g. nothing else binds Ctrl+Shift+W today, but if a future
		// binding does, this guard keeps the action panel-scoped).
		// Closes the visible panel tab of any kind (panel.go).
		m.closeActivePanelTab()
		return m, nil
	case keymap.ActionTerminalNextTab:
		if m.termOpen {
			m.cycleTerminalTab(1)
			return m, nil
		}
		// Panel closed — fall through to ActionNextBuffer behaviour so
		// Ctrl+Shift+PgDown still cycles editor buffers when there's no
		// terminal context.
		if m.nvim != nil {
			_ = m.nvim.Command("bnext")
		}
		return m, nil
	case keymap.ActionTerminalPrevTab:
		if m.termOpen {
			m.cycleTerminalTab(-1)
			return m, nil
		}
		if m.nvim != nil {
			_ = m.nvim.Command("bprevious")
		}
		return m, nil
	case keymap.ActionCloseBuffer:
		id := m.currentBufferID()
		if id != 0 && m.promptCloseBufferIfDirty(id) {
			return m, nil
		}
		if buf, ok := m.findBuffer(id); ok {
			m.pushClosed(buf.Path)
		}
		if m.nvim != nil {
			_ = m.nvim.Command("bdelete")
		}
		return m, nil
	case keymap.ActionNextBuffer:
		if m.nvim != nil {
			_ = m.nvim.Command("bnext")
		}
		return m, nil
	case keymap.ActionPrevBuffer:
		if m.nvim != nil {
			_ = m.nvim.Command("bprevious")
		}
		return m, nil
	case keymap.ActionQuickOpen:
		m.picker = picker.NewWith(" Go to file ", func() []picker.Item {
			return loadFiles()
		})
		m.picker.SetSize(m.w, m.h)
		m.pickerOpen = true
		m.pickerKind = pickerKindFiles
		return m, m.picker.Init()
	case keymap.ActionCommandPalette:
		items := m.commandPaletteItems() // palette_refresh.go
		m.picker = picker.NewItems(" Command Palette ", items)
		m.picker.SetSize(m.w, m.h)
		m.pickerOpen = true
		m.pickerKind = pickerKindPalette
		return m, m.picker.Init()
	case keymap.ActionFind:
		// Re-open: keep an existing findbar's toggle state if it's already
		// open (just collapse the replace row); otherwise start fresh and
		// prefill from the current visual selection (VS-Code-style — if
		// the user has text selected, it lands in the search field).
		var cmd tea.Cmd
		if !m.findOpen {
			m.find = findbar.New()
			m.findApplied = ""
			if sel := m.getNvimSelection(); sel != "" {
				m.find.SetQuery(sel)
				m.applySearch(sel)
			}
			m.findOpen = true
			cmd = m.find.Init()
		}
		m.find.EnableReplace(false)
		m.applyLayout()
		return m, cmd
	case keymap.ActionReplaceInFile:
		// Ctrl+H opens the unified findbar in expanded (Replace) mode and,
		// like Ctrl+F, seeds the find input with whatever's currently
		// selected so the user can jump straight to typing the
		// replacement. The legacy `internal/replacebar` package is still
		// intact but no longer instantiated from here.
		var cmd tea.Cmd
		if !m.findOpen {
			m.find = findbar.New()
			m.findApplied = ""
			if sel := m.getNvimSelection(); sel != "" {
				m.find.SetQuery(sel)
				m.applySearch(sel)
			}
			m.findOpen = true
			cmd = m.find.Init()
		}
		m.find.EnableReplace(true)
		m.applyLayout()
		return m, cmd
	case keymap.ActionDuplicateLine:
		if m.nvim != nil {
			_ = m.nvim.Input("<M-S-Down>")
		}
		return m, nil
	case keymap.ActionToggleComment:
		m.toggleLineComment()
		return m, nil
	case keymap.ActionCopy:
		m.editorCopy()
		return m, nil
	case keymap.ActionPaste:
		m.editorPaste()
		return m, nil
	case keymap.ActionCut:
		m.editorCut()
		return m, nil
	case keymap.ActionCodeActions:
		return m, m.fetchCodeActionsCmd()
	case keymap.ActionApplyPreferredCodeAction:
		// If we have a cached preferred action from a recent fetch, fire
		// it directly. Otherwise fall back to opening the picker (same
		// flow as Ctrl+.) so the user still gets to act.
		if m.preferredCodeAction != nil {
			return m, m.applyPreferredCodeActionFromCache()
		}
		return m, m.fetchCodeActionsCmd()
	case keymap.ActionGotoSymbolInFile:
		return m, m.fetchSymbolsCmd()
	case keymap.ActionToggleBookmark:
		return m, m.toggleBookmark()
	case keymap.ActionShowBookmarks:
		return m, m.fetchBookmarksCmd()
	case keymap.ActionGotoLine:
		m.openGotoLinePrompt()
		return m, nil
	case keymap.ActionSplitVertical:
		if m.nvim != nil {
			_ = m.nvim.Command("vsplit")
		}
		return m, nil
	case keymap.ActionSplitHorizontal:
		if m.nvim != nil {
			_ = m.nvim.Command("split")
		}
		return m, nil
	case keymap.ActionCloseSplit:
		if m.nvim != nil {
			// `:close` shuts the current window without touching the buffer
			// (so the file stays open in the buffer list). `:quit` would
			// also work but :close is mode-safer.
			_ = m.nvim.Command("close")
		}
		return m, nil
	case keymap.ActionFormatDocument:
		return m, m.formatDocumentCmd()
	case keymap.ActionOpenRecent:
		return m, m.openRecentFilePicker()
	case keymap.ActionToggleWordWrap:
		return m, m.toggleWordWrap()
	case keymap.ActionAlternateFile:
		m.alternateFile()
		return m, nil
	case keymap.ActionNextDiagnostic:
		m.gotoNextDiagnostic()
		return m, nil
	case keymap.ActionPrevDiagnostic:
		m.gotoPrevDiagnostic()
		return m, nil
	case keymap.ActionToggleHidden:
		return m, m.toggleHiddenFiles()
	case keymap.ActionShowCheatSheet:
		m.openCheatSheet()
		return m, nil
	case keymap.ActionHover:
		return m, m.hoverCmd()
	case keymap.ActionFindReferences:
		return m, m.fetchReferencesCmd()
	case keymap.ActionReplaceInWorkspace:
		m.openReplaceInWorkspacePrompt()
		return m, nil
	case keymap.ActionGotoTypeDef:
		return m, m.gotoTypeDefCmd()
	case keymap.ActionGotoImplementation:
		return m, m.gotoImplementationCmd()
	case keymap.ActionRunTests:
		return m, m.runTestsCmd()
	case keymap.ActionRunTask: // Group C
		return m, m.openTaskPicker()
	case keymap.ActionRerunTask: // Group C
		return m, m.rerunLastTask()
	case keymap.ActionShowProblems: // Group C
		return m, m.showProblemsPanel()
	case keymap.ActionGitBlameLine:
		return m, m.gitBlameCurrentLine()
	case keymap.ActionFileHistory:
		return m, m.gitFileHistoryPicker()
	case keymap.ActionToggleZenMode:
		return m, m.toggleZenMode()
	case keymap.ActionReloadWindow:
		return m, m.reloadWindow()
	case keymap.ActionDetachSession:
		return m, m.detachSession()
	case keymap.ActionServicesFocus: // services_state.go
		return m, m.revealServicesView(true)
	case keymap.ActionDatabasesFocus:
		return m, m.revealDatabasesView(true)
	case keymap.ActionToggleAutoSave:
		return m, m.toggleAutoSave()
	case keymap.ActionWebStop: // web_panel.go: the kill switch
		return m, m.stopWebPanel()
	case keymap.ActionNextHunk:
		return m, m.gotoNextHunk()
	case keymap.ActionPrevHunk:
		return m, m.gotoPrevHunk()
	case keymap.ActionStageHunk:
		return m, m.gitStageHunk()
	case keymap.ActionUnstageHunk:
		return m, m.gitUnstageHunk()
	case keymap.ActionDiscardHunk:
		return m, m.gitDiscardHunk()
	case keymap.ActionStageLines:
		return m, m.gitStageLines()
	case keymap.ActionUnstageLines:
		return m, m.gitUnstageLines()
	case keymap.ActionReloadBuffer:
		return m, m.reloadBuffer()
	case keymap.ActionOpenURL:
		return m, m.openURLUnderCursor()
	case keymap.ActionPinTab:
		return m, m.togglePinActiveTab()
	case keymap.ActionCopyFileRef:
		return m, m.copyFileLineRef()
	case keymap.ActionShowSnippetPicker:
		return m, m.openSnippetPicker()
	case keymap.ActionMarkdownPreview:
		if cmd := m.openPreviewCmd(); cmd != nil {
			return m, cmd
		}
		return m, nil
	case keymap.ActionWorkspaceSearch:
		m.openFindInFilesPrompt()
		return m, nil
	case keymap.ActionRevealFile:
		m.revealActiveFileInExplorer()
		return m, nil
	case keymap.ActionReopenClosed:
		return m, m.reopenClosed()
	case keymap.ActionClipboardHistory:
		return m, m.openClipboardPicker()
	case keymap.ActionToggleInlayHints:
		m.toggleInlayHints()
		return m, nil
	case keymap.ActionNextSearchResult:
		return m, m.findResultNav(1)
	case keymap.ActionPrevSearchResult:
		return m, m.findResultNav(-1)
	case keymap.ActionPickTheme:
		return m, m.openThemePicker()
	case keymap.ActionDebugToggleBreakpoint:
		return m, m.dapToggleBreakpoint()
	case keymap.ActionDebugStepOver:
		return m, m.dapStepOver()
	case keymap.ActionDebugStepInto:
		return m, m.dapStepInto()
	case keymap.ActionDebugStepOut:
		return m, m.dapStepOut()
	case keymap.ActionDebugStartContinue: // Group D
		return m, m.dapStart()
	case keymap.ActionDebugStop: // Group D
		return m, m.dapStop()
	case keymap.ActionShowBufferInfo:
		return m, m.openBufferInfo()
	case keymap.ActionHTTPSend:
		return m, m.httpSendAction()
	case keymap.ActionToggleActionsPanel:
		m.toggleActionsPanel()
		m.applyLayout()
		return m, nil
	case keymap.ActionItermocToggle:
		return m, m.toggleItermoc()
	case keymap.ActionLayoutOpen: // layout_palette.go
		return m, m.openLayoutPicker()
	case keymap.ActionWorktreeView: // worktrees_keys.go
		return m, m.revealWorktrees()
	case keymap.ActionWorktreeJump: // worktrees_jump.go
		return m, m.worktreeJump()
	case keymap.ActionGitCIFix: // G-CI (ci_card.go)
		return m, m.ciFixWithAI()
	// Group A — AI keys.
	case keymap.ActionAITriggerInline, keymap.ActionAIEditSelection, keymap.ActionAIToggleInline, keymap.ActionAINextProfile,
		keymap.ActionAIToggleAgents:
		if matchedAction == keymap.ActionAITriggerInline {
			if cmd, ok := m.termFixKey(); ok { // U9b: Alt+\ on a failed command
				return m, cmd
			}
		}
		cmd, _ := m.dispatchAIPalette(aiActionForKey(matchedAction))
		return m, cmd
	}
	return m.dispatchToFocus(msg)
}

// toggleInlayHints flips the LSP inlay-hint display via the appropriate API
// for the running Neovim version. Authoritative state lives in nvim
// (vim.lsp.inlay_hint); m.inlayHintsOn is a UI mirror so callers can show
// the current state if needed. No-op on Neovim < 0.10 (pcall swallows the
// missing API call) and when nvim isn't attached.
func (m *Model) toggleInlayHints() {
	if m.nvim == nil {
		return
	}
	m.inlayHintsOn = !m.inlayHintsOn
	// The Lua snippet is self-contained: it asks vim.lsp.inlay_hint whether
	// it's currently on, then flips it. Keeping the toggle decision inside
	// Lua avoids races with the actual nvim state if our mirror drifts.
	const toggleLua = `
local ih = vim.lsp.inlay_hint
if ih == nil then
  if vim.lsp.buf and vim.lsp.buf.inlay_hint then
    pcall(vim.lsp.buf.inlay_hint, 0, nil)
  end
  return
end
local on = false
if ih.is_enabled then
  local ok, val = pcall(ih.is_enabled)
  if ok then on = val and true or false end
end
if ih.enable then
  pcall(ih.enable, not on)
end
`
	_ = m.nvim.ExecLua(toggleLua)
}

// editorCopy yanks the active selection (any visual flavour) or the current
// line (otherwise) into nvim's `+` register, then ALSO pushes the
// resulting text into the host OS clipboard via golang.design/x/clipboard.
// The Go-side push is what makes the copy visible to other apps — nvim's
// `+` register relies on a clipboard provider (xclip / xsel / wl-copy)
// being installed, which isn't guaranteed on every box. Writing from Go
// uses the OS APIs directly and works without external binaries.
func (m *Model) editorCopy() {
	if m.nvim == nil {
		return
	}
	out, err := m.nvim.EvalLuaString(`
local mode = vim.api.nvim_get_mode().mode
local m1 = mode:sub(1,1)
local visual = m1 == 'v' or m1 == 'V' or mode:byte(1) == 22
-- Yank into the unnamed register, not "+: "+ needs a clipboard provider
-- (xclip / wl-copy) that many machines don't have. Go pushes the text to
-- the OS clipboard itself.
if visual then
  vim.cmd('normal! y')
else
  vim.cmd('normal! yy')
end
vim.cmd('startinsert')
local text = vim.fn.getreg('"')
if vim.fn.has('clipboard') == 1 then pcall(vim.fn.setreg, '+', text) end
return (visual and 'C:' or 'L:') .. text
`)
	out = m.noteLineCopy(out)
	if err == nil && out != "" {
		safeClipboardWrite(out)
		// Also emit OSC 52 so the user's *local* clipboard (their
		// laptop) gets the text when termocode is running over SSH.
		// safeClipboardWrite alone only reaches the server clipboard.
		emitOSC52(out)
	}
}

// editorCut deletes the selection / current line into the `+` register and
// returns the user to Insert mode. Also pushes the cut text to the host
// OS clipboard from Go so the copy is visible outside nvim even when
// xclip / xsel / wl-copy aren't installed.
func (m *Model) editorCut() {
	if m.nvim == nil {
		return
	}
	out, err := m.nvim.EvalLuaString(`
local mode = vim.api.nvim_get_mode().mode
local m1 = mode:sub(1,1)
local visual = m1 == 'v' or m1 == 'V' or mode:byte(1) == 22
-- Yank into the unnamed register, not "+: "+ needs a clipboard provider
-- (xclip / wl-copy) that many machines don't have. Go pushes the text to
-- the OS clipboard itself.
if visual then
  vim.cmd('normal! d')
else
  vim.cmd('normal! dd')
end
vim.cmd('startinsert')
local text = vim.fn.getreg('"')
if vim.fn.has('clipboard') == 1 then pcall(vim.fn.setreg, '+', text) end
return (visual and 'C:' or 'L:') .. text
`)
	out = m.noteLineCopy(out)
	if err == nil && out != "" {
		safeClipboardWrite(out)
		// See editorCopy: OSC 52 is what reaches the local clipboard
		// over SSH; safeClipboardWrite is the local-build fallback.
		emitOSC52(out)
	}
}

// safeClipboardWrite pushes `s` to the OS clipboard, swallowing panics
// from golang.design/x/clipboard — the library hard-panics when built
// with CGO_ENABLED=0 (its native backend is unavailable). In that case
// we fall back to nvim's own `+` register clipboard provider, which the
// caller already populated via `"+y` / `"+d` before calling here. In
// Termux it runs termux-clipboard-set (clipHost).
func safeClipboardWrite(s string) {
	if h := realClipHost(); h.termux() {
		if clipboardSink.Load() == nil && !headless() {
			h.toolWrite(s)
		}
		return
	}
	if !clipboardReady() {
		return
	}
	defer func() {
		_ = recover()
	}()
	clipLibWrite(s)
}

// editorPaste replaces the selection (or inserts at cursor) with the
// system-clipboard contents. Uses nvim_paste which is the API designed
// for arbitrary-mode text injection — works correctly from Insert and
// from Visual without needing the <C-O> trampoline that caused the
// `"+p` literal-text bug.
func (m *Model) editorPaste() {
	if m.nvim == nil {
		return
	}
	// The OS clipboard read from Go is the source of truth: nvim's "+
	// register is empty when no clipboard provider is installed. Fall back
	// to "+ and then the unnamed register (last in-editor copy).
	clip := readClipboardText()
	_ = m.nvim.ExecLuaArgs(`
local clip, line_copy = ...
local mode = vim.api.nvim_get_mode().mode
local m1 = mode:sub(1,1)
local visual = m1 == 'v' or m1 == 'V' or mode:byte(1) == 22
if visual then
  -- delete the selection into the black-hole register so the paste
  -- below uses the clipboard contents, not the just-deleted text.
  vim.cmd('normal! "_d')
end
if clip == '' and vim.fn.has('clipboard') == 1 then clip = vim.fn.getreg('+') end
if clip == '' then clip = vim.fn.getreg('"') end
-- Whole-line copy: decided after the fallbacks, so it also works with no
-- OS clipboard (the text then comes from the unnamed register).
local linewise = line_copy ~= '' and clip == line_copy
if clip ~= '' then
  if linewise and not visual then
    -- VSCode: a whole-line copy (no selection) pastes as a new line above.
    vim.api.nvim_put(vim.split((clip:gsub('\n$', '')), '\n', { plain = true }), 'l', false, false)
  else
    vim.api.nvim_paste(clip, true, -1)
  end
end
vim.cmd('startinsert')
`, clip, m.lastLineCopy)
}

// noteLineCopy strips the "L:" / "C:" marker returned by the copy / cut
// Lua and remembers whole-line copies, so editorPaste can paste them as a
// new line (VSCode behaviour) while the clipboard still holds that text.
func (m *Model) noteLineCopy(out string) string {
	switch {
	case strings.HasPrefix(out, "L:"):
		out = out[2:]
		m.lastLineCopy = out
	case strings.HasPrefix(out, "C:"):
		out = out[2:]
		m.lastLineCopy = ""
	}
	return out
}

// toggleLineComment toggles the comment on the current line / selection.
// nvim 0.10+ ships `gc` / `gcc` built-in; nvim 0.9 doesn't have them, so
// we fall back to our own Lua helpers (_toggle_comment_line and
// _toggle_comment_visual) defined in lsp_lua.go. The Lua helpers read
// commentstring per filetype so Go / JS / Python / etc. all work
// without any per-language plumbing on the Go side.
func (m *Model) toggleLineComment() {
	if m.nvim == nil {
		return
	}
	switch m.editorMode {
	case "v", "V", "visual", "vs", "Vs":
		// Use the Lua-defined helper which exits visual mode, applies
		// comments to the saved range, and restores the selection.
		_ = m.nvim.ExecLua(`
			if _G._toggle_comment_visual then _G._toggle_comment_visual()
			else pcall(vim.cmd, 'normal gc') end
		`)
	default:
		_ = m.nvim.ExecLua(`
			if _G._toggle_comment_line then _G._toggle_comment_line()
			else pcall(vim.cmd, 'normal gcc') end
		`)
	}
}

// reopenClosed pops the most recently closed editor's path off the ring and
// re-opens it via nvim. Toast feedback in every branch so the user knows
// what happened — silent returns made it look like the action hung.
func (m *Model) reopenClosed() tea.Cmd {
	path, ok := m.popClosed()
	if !ok {
		var toastCmd tea.Cmd
		m.toast, toastCmd = m.toast.Push(toast.Info, "No recently closed editors")
		return toastCmd
	}
	if m.nvim == nil {
		return nil
	}
	// Pass the path through nvim's own fnameescape so spaces / special
	// chars survive the :edit parser without relying on shell-style
	// quoting (which nvim's :edit would treat as literal characters in
	// the filename, opening a file whose name actually contains the
	// quotes — that's the "wrong content" the user saw).
	m.ensureEditorWindowCurrent()
	_ = m.nvim.Command(fmt.Sprintf(`execute 'edit ' . fnameescape(%q)`, path))
	m.focus = FocusEditor
	var toastCmd tea.Cmd
	m.toast, toastCmd = m.toast.PushDetail(toast.Info, "Reopened", filepath.Base(path))
	return toastCmd
}

// revealActiveFileInExplorer expands the explorer's tree as needed to show the
// currently-active editor's file, focuses the explorer pane, and ensures the
// sidebar is visible. No-ops silently if the editor has no active path.
func (m *Model) revealActiveFileInExplorer() {
	path := m.editor.Path()
	if path == "" {
		return
	}
	if !m.showExp {
		m.showExp = true
		m.applyLayout()
	}
	m.explorer.RevealPath(path)
	m.focus = FocusExplorer
}

func (m *Model) handlePickerSelect(msg picker.SelectMsg) tea.Cmd {
	switch m.pickerKind {
	case pickerKindFiles:
		if termimg.IsImagePath(msg.ID) {
			return m.openImagePreview(msg.ID)
		}
		if !isSupportedFile(msg.ID) {
			var c tea.Cmd
			t, d := unsupportedFileMessage(msg.ID)
			m.toast, c = m.toast.PushDetail(toast.Warn, t, d)
			return c
		}
		if m.nvim != nil {
			m.ensureEditorWindowCurrent()
			m.fetchStateSoon()
			_ = m.nvim.OpenFile("edit", msg.ID)
		}
		m.explorer.RevealPath(msg.ID)
		m.focus = FocusEditor
	case pickerKindPalette:
		// dispatch action by ID
		return m.dispatchPaletteAction(msg.ID)
	case pickerKindTheme:
		m.endThemePreview(true)
		m.applyTheme(msg.ID)
		return m.onSetupThemePicked(true)
	case pickerKindSettingChoice:
		m.settingPromptID = m.settingChoiceRow
		return m.applySettingValue(msg.ID)
	case pickerKindImportSource:
		return m.onImportSourcePicked(msg.ID)
	case pickerKindClipboard:
		// msg.ID looks like "clip-N" where N is the index into the ring.
		var idx int
		if _, err := fmt.Sscanf(msg.ID, "clip-%d", &idx); err == nil {
			items := m.clipboardPickerItems()
			if idx >= 0 && idx < len(items) {
				return m.pasteClipboardEntry(items[idx].Content)
			}
		}
	case pickerKindProblems:
		m.jumpToProblem(msg.ID)
	case pickerKindTasks: // Group C
		return m.handleTasksPickerSelect(msg.ID)
	case pickerKindCodeAction:
		return m.applySelectedCodeAction(msg.ID)
	case pickerKindSymbols:
		m.jumpToSymbol(msg.ID)
	case pickerKindWorkspaceSymbols:
		m.jumpToWorkspaceSymbol(msg.ID)
	case pickerKindBranches:
		return m.gitCheckoutSelected(msg.ID)
	case pickerKindRecentFiles:
		if termimg.IsImagePath(msg.ID) {
			return m.openImagePreview(msg.ID)
		}
		if !isSupportedFile(msg.ID) {
			var c tea.Cmd
			t, d := unsupportedFileMessage(msg.ID)
			m.toast, c = m.toast.PushDetail(toast.Warn, t, d)
			return c
		}
		if m.nvim != nil {
			m.ensureEditorWindowCurrent()
			m.fetchStateSoon()
			_ = m.nvim.OpenFile("edit", msg.ID)
		}
		m.explorer.RevealPath(msg.ID)
		m.focus = FocusEditor
	case pickerKindWorkspaces:
		return m.openWorkspace(msg.ID)
	case pickerKindWorktreeJump: // worktrees_jump.go
		return m.onWorktreeJumpPicked(msg.ID)
	case pickerKindAgentBoard: // agent_board.go (CMP-2)
		return m.onAgentBoardPicked(msg.ID)
	case pickerKindWTUnpack: // worktrees_move.go
		return m.onWTUnpackPicked(msg.ID)
	case pickerKindWTSessions: // worktrees_sessions.go
		return m.onWTSessionPicked(msg.ID)
	case pickerKindWTSessionAgent: // worktrees_sessions.go
		return m.onWTSessionAgentPicked(msg.ID)
	case pickerKindWTCleanup: // worktrees_cleanup.go: a row ticks, the first row goes on
		return m.onWTCleanupPicked(msg.ID)
	case pickerKindSpecOpen: // specs_ui.go
		return m.openSpecCard(msg.ID)
	case pickerKindWTRef: // worktrees_new.go: back to the dialog with the start point
		m.reopenWTForm(msg.ID)
		return nil
	case pickerKindStash:
		return m.applyStashSelected(msg.ID)
	case pickerKindDiffLeft:
		return m.onDiffLeftPicked(msg.ID)
	case pickerKindDiffRight:
		return m.onDiffRightPicked(msg.ID)
	case pickerKindGitLog:
		return m.showCommitFromPicker(msg.ID)
	case pickerKindRebaseFrom:
		return m.gitRebaseFromCmd(msg.ID)
	case pickerKindFixupInto:
		return m.gitFixupIntoCmd(msg.ID)
	case pickerKindReflog:
		return m.onReflogPicked(msg.ID)
	case pickerKindGitTagDelete, pickerKindGitTagPush, pickerKindGitTagDeleteRemote, pickerKindGitTagDetails: // git_tags_remotes.go
		return m.onGitTagPicked(m.pickerKind, msg.ID)
	case pickerKindGitRemotes:
		return m.onRemotePicked(msg.ID)
	case pickerKindGitRemoteAction:
		return m.onRemoteActionPicked(msg.ID)
	case pickerKindGitUpstream:
		return m.onUpstreamPicked(msg.ID)
	case pickerKindCommitHistory: // git_commit_msg.go
		return m.onCommitHistoryPicked(msg.ID)
	case pickerKindCoAuthor:
		return m.onCoAuthorPicked(msg.ID)
	case pickerKindStashMode: // git_stash_reset.go
		return m.onStashModePicked(msg.ID)
	case pickerKindStashPick:
		return m.onStashPicked(msg.ID)
	case pickerKindStashAction:
		return m.onStashActionPicked(msg.ID)
	case pickerKindResetMode:
		return m.onResetModePicked(msg.ID)
	case pickerKindBlameOptions: // git_blame_view.go
		return m.onBlameOptionPicked(msg.ID)
	case pickerKindDeleteBranch: // git_branch_ops.go
		return m.onDeleteBranchPicked(msg.ID)
	case pickerKindBranchFrom:
		return m.onBranchFromPicked(msg.ID)
	case pickerKindMergeBranch:
		return m.onMergeBranchPicked(msg.ID)
	case pickerKindTags:
		return m.checkoutTagSelected(msg.ID)
	case pickerKindHelpGuide:
		return m.onHelpGuidePicked(msg.ID)
	case pickerKindSnippet:
		return m.insertSnippetBody(msg.ID)
	case pickerKindRemoveRoot:
		return m.removeRootFromPicker(msg.ID)
	case pickerKindSettings:
		return m.onSettingsRowSelected(msg.ID)
	case pickerKindThemeEditor:
		return m.onThemeEditorRowSelected(msg.ID)
	case pickerKindKeybinding:
		return m.onKeybindingRowSelected(msg.ID)
	case pickerKindToolManager:
		return m.onToolRowSelected(msg.ID)
	case pickerKindSnippetManager: // Group H
		return m.onSnippetManagerSelected(msg.ID)
	case pickerKindDebugConfig: // Group D
		return m.onDebugConfigPicked(msg.ID)
	case pickerKindSetupStep:
		return m.pressSetupButton(msg.ID)
	case pickerKindExt: // Group I
		return m.extPickSelect(msg.ID)
	case pickerKindRegistryProvider: // containers_registries.go
		return m.onRegistryPicked(msg.ID)
	case pickerKindLayoutOpen: // layout_palette.go
		return m.onLayoutOpenPicked(msg.ID)
	case pickerKindContainerLSPWhere: // container_lsp.go
		return m.onContainerLSPWherePicked(msg.ID)
	case pickerKindLayoutDelete: // layout_delete.go
		return m.onLayoutDeletePicked(msg.ID)
	case pickerKindSecretStore: // secrets_store_ui.go
		return m.onSecretsStoreSelected(msg.ID)
	case pickerKindContainerSearch: // containers_remote.go
		return m.onSearchPicked(msg.ID)
	case pickerKindContainerFiles: // containers_files.go
		return m.onContainerFilePicked(msg.ID)
	case pickerKindContainerLogs: // containers_logsui.go
		return m.onContainerLogsPicked(msg.ID)
	case pickerKindRegistryCatalog: // containers_registry_more.go
		return m.onCatalogPicked(msg.ID)
	case pickerKindFeatures: // features.go
		return m.onFeaturePicked(msg.ID)
	default:
		if cmd, ok := m.handleGitxPickerSelect(msg.ID); ok { // gitx_hub.go
			return cmd
		}
		if cmd, ok := m.handlePRPickerSelect(msg.ID); ok { // pr_list.go
			return cmd
		}
		if cmd, ok := m.handleAIPickerSelect(msg.ID); ok { // Group A
			return cmd
		}
		if cmd, ok := m.handleHTTPPickerSelect(msg.ID); ok { // HTTP client
			return cmd
		}
	}
	return nil
}

func (m Model) dispatchToFocus(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.focus {
	case FocusExplorer:
		// The "explorer" focus actually means "the sidebar panel": route
		// keys to whichever pane the activity bar currently shows.
		if k, ok := msg.(tea.KeyMsg); ok && m.isExtSidebar() { // Group I
			return m, m.handleExtSidebarKey(k)
		}
		switch m.activity.Active() {
		case activity.ViewRun: // Group D (debug_view.go)
			if k, ok := msg.(tea.KeyMsg); ok {
				return m, m.handleRunSidebarKey(k)
			}
		case activity.ViewGit:
			// Git sidebar has its own keymap (s/d/c/x/r + j/k/g/G/Enter).
			// Route key events through it; non-key events fall through to
			// the explorer Update so mouse / size events still apply.
			if k, ok := msg.(tea.KeyMsg); ok {
				newM, gcmd, _ := m.handleGitSidebarKey(k)
				return newM, gcmd
			}
			m.explorer, cmd = m.explorer.Update(msg)
		case activity.ViewTests: // Group E: Testing view keys (test_explorer.go)
			if k, ok := msg.(tea.KeyMsg); ok {
				return m.handleTestsSidebarKey(k)
			}
		case activity.ViewServices: // services_actions.go
			if k, ok := msg.(tea.KeyMsg); ok {
				return m.handleServicesSidebarKey(k)
			}
		case activity.ViewKubernetes: // kube_keys.go
			if k, ok := msg.(tea.KeyMsg); ok {
				return m.handleKubeSidebarKey(k)
			}
		case activity.ViewWorktrees: // worktrees_keys.go
			if k, ok := msg.(tea.KeyMsg); ok {
				return m.handleWTSidebarKey(k)
			}
		case activity.ViewDatabases: // db_actions.go
			if k, ok := msg.(tea.KeyMsg); ok {
				return m.handleDatabasesSidebarKey(k)
			}
		case activity.ViewItermoc: // itermoc_actions.go
			if k, ok := msg.(tea.KeyMsg); ok {
				return m.handleItermocSidebarKey(k)
			}
		case activity.ViewRuns: // runs_state.go
			if k, ok := msg.(tea.KeyMsg); ok {
				return m.handleRunsSidebarKey(k)
			}
		case activity.ViewWorkflows: // workflows_keys.go
			if k, ok := msg.(tea.KeyMsg); ok {
				return m.handleWorkflowsSidebarKey(k)
			}
		default:
			// Files pane: intercept the Delete / `d` chord here so the
			// confirm modal opens with the multi-selection (or the
			// cursor row as a fallback). Anything else flows into the
			// explorer's own Update for cursor motion, expand/collapse,
			// shift+arrow range select, ctrl+space toggle, etc.
			if k, ok := msg.(tea.KeyMsg); ok {
				switch k.String() {
				case keymap.ExplorerPreviewKey:
					return m, m.toggleExplorerPreview()
				case keymap.ExplorerRenameKey, keymap.ExplorerRenameAltKey:
					m.renameExplorerSelection()
					return m, nil
				case "delete", "d":
					targets := m.explorer.Selection()
					if len(targets) == 0 {
						if p := m.explorer.CursorPath(); p != "" {
							targets = []string{p}
						}
					}
					if len(targets) > 0 {
						m.openBulkDeleteConfirm(targets)
					}
					return m, nil
				}
			}
			m.explorer, cmd = m.explorer.Update(msg)
			// Tree expansion may have changed (Enter/click toggles a dir);
			// persist so a relaunch can restore the same shape.
			m.persistExplorerState()
		}
	case FocusEditor:
		m.editor, cmd = m.editor.Update(msg)
	}
	return m, cmd
}

// persistExplorerState writes a fresh snapshot of the explorer tree's
// expanded directories to the session file. Called whenever the explorer
// might have changed shape (key toggle, click toggle).
func (m *Model) persistExplorerState() {
	m.ensureSessionWriter().expandedChanged(m.explorer.ExpandedPaths())
}

func (m *Model) applyLayout() {
	// Zen mode collapses the layout to just the editor — full width, full
	// height, no chrome. Skip the rest of the math entirely.
	if m.zenMode {
		pane := m.editorPaneLayout()
		m.editor.SetSize(pane.W, pane.H)
		m.sendNvimResize(pane.W, pane.H)
		return
	}
	bodyH := m.h - 1
	if bodyH < 1 {
		bodyH = 1
	}

	// Activity bar now spans the full screen height — the status bar
	// has been confined to the editor column, so the activity column's
	// background runs all the way to the bottom edge instead of stopping
	// one row short of it.
	m.activity.SetHeight(m.h)

	// Migrate uninitialized models (created via struct literal in tests, etc.)
	// to the default explorer width so layout math doesn't divide by zero.
	if m.explorerWidth <= 0 {
		m.explorerWidth = defaultExplorerWidth
	}
	if m.explorer.PreviewEnabled() && m.explorerPreviewWidth > 0 {
		if m.w >= 100 {
			m.explorerWidth = min(76, m.w-45)
		} else {
			m.explorerWidth = m.explorerPreviewWidth
		}
	}
	// A sidebar width dragged in a wide window (or the one kept for the preview) must still leave the editor
	// some room after the window shrinks; otherwise every row is wider
	// than the screen and wraps.
	if maxExp := m.w - activity.Width - editorScrollbarWidth - minEditorPaneWidth; m.w > 0 && m.explorerWidth > maxExp {
		m.explorerWidth = max(maxExp, explorerMinWidth)
	}
	// Editor pane geometry: one source of truth shared with renderBase
	// and the mouse hit tests.
	pane := m.editorPaneLayout()
	edPaneW, editorH := pane.W, pane.H
	// Integrated terminal tab bar: the bar lives INSIDE the terminal panel
	// (it's the topmost row of the panel and doubles as the drag-resize
	// handle — see spliceTerminalTabBar). nvim renders the full editorH
	// rows; the splice overpaints the topmost row of nvim's terminal split
	// with the bar. So no extra row is stolen from nvim's grid.
	//
	// Minimized mode: terminal split is squashed to 1 row, which the splice
	// also overpaints with the bar; the whole panel collapses to a single
	// row that's still grabbable for un-minimize.
	nvimEditorH := editorH
	// Tab bar shares the editor pane's right edge with the ⋮ overflow
	// glyph. Reserve those cells BEFORE handing the width to the tab bar
	// so its clamp / scroll math (and its right-edge ▶ overflow indicator)
	// don't collide with the glyph the renderer overpaints later. Without
	// this reservation the glyph stomps the rightmost tab cell and — when
	// many tabs overflow — the indicator math fights with the overpaint
	// and the strip ends up looking blank.
	tabsW := edPaneW - overflowMenuReservedCells
	if tabsW < 1 {
		tabsW = 1
	}
	m.tabs.SetWidth(tabsW)
	m.find.SetWidth(edPaneW)
	m.replace.SetWidth(edPaneW)

	// Mirror overlayFindBarInEditorLines' splice math so the find bar's stored
	// anchor matches where it actually renders. HandleMouse consumes this
	// via Bounds() to do screen-coord hit-testing on the ↑ / ↓ / × glyphs.
	{
		editorStart := pane.X
		topRow := pane.Top + 1 // hover 1 row down from editor body top
		const rightInset = 2
		leftCol := editorStart + edPaneW - m.find.PanelWidth() - rightInset
		if leftCol < editorStart+1 {
			leftCol = editorStart + 1
		}
		m.find.SetAnchor(leftCol, topRow)
	}

	// Sidebar reserves 1 row for the header (only for non-Git views; Git's
	// sidebar already renders its own header row). The sidebar now runs
	// the full screen height (the status bar no longer slots under it),
	// so the body height is m.h - 1 instead of bodyH - 1.
	sidebarH := m.h - 1
	if sidebarH < 1 {
		sidebarH = 1
	}
	// reserve 1 col on the right for the sidebar's right-edge divider.
	// Explorer renders its own header+footer chrome and so takes the full
	// screen height (m.h).
	m.explorer.SetTerminalWidth(m.w)
	m.explorer.SetSize(m.explorerWidth-1, m.h)
	m.editor.SetSize(edPaneW, nvimEditorH)
	// Status bar is confined to the editor column now (renderBase sets
	// the width per-frame too, but seeding it here keeps any synchronous
	// View() callers — e.g. tests — from rendering an over-wide bar).
	m.status.SetWidth(edPaneW)
	m.picker.SetSize(m.w, m.h)
	m.recents.SetSize(m.w, m.h)

	// Push the size (and the bottom panel height) into nvim. During a
	// splitter drag this is coalesced to ≤ 30 resizes/s, with the final
	// size sent on release (resize_throttle.go). resizeTerminalSplit is a
	// no-op when the panel isn't open or the height is unchanged.
	if m.nvim != nil && m.nvimAttached && edPaneW > 0 && nvimEditorH > 0 {
		m.sendNvimResize(edPaneW, nvimEditorH)
	} else {
		m.resizeTerminalSplit()
	}
}

// refreshBreadcrumbs derives the breadcrumb segments from the editor's path.
// We strip the project root prefix when possible so the breadcrumbs read like
// "internal › app › view.go" rather than "/home/.../termocode/internal/app/...".
// Symbol-level segments (e.g. the enclosing function name) are deliberately
// NOT appended here in v1 — that would require a synchronous LSP request on
// every cursor-move StateMsg. The sticky-scroll strip carries the same
// information for now, and a follow-up can append the symbol once we have
// it cached on the model side.
//
// An empty path produces an empty slice, which suppresses the strip entirely.
func (m *Model) refreshBreadcrumbs(path string) {
	prev := m.breadcrumbs
	m.breadcrumbs = m.breadcrumbs[:0]
	// In the side-by-side diff each pane's winbar already labels its file, so
	// the breadcrumb/sticky strip is just a redundant third header row — hide
	// it (and the sticky context) for the whole diff view.
	if m.gitDiffActive {
		hadSticky := m.stickyContext != ""
		m.stickyContext = ""
		if len(prev) > 0 || hadSticky {
			m.applyLayout()
		}
		return
	}
	// The Find Results page has its own header rows; a breadcrumb would
	// only show the temp folder its buffer is named after.
	if path == "" || isFindResultsPath(path) || isHTTPPagePath(path) || isDBResultPath(path) || isRunsPagePath(path) || isItermocPagePath(path) || isWfxPagePath(path) {
		if len(prev) > 0 {
			m.applyLayout()
		}
		return
	}
	if segs, ok := m.databaseConsoleCrumbs(path); ok {
		m.breadcrumbs = append(m.breadcrumbs, segs...)
		if len(prev) == 0 {
			m.applyLayout()
		}
		return
	}
	// Terminal buffers are named term://{cwd}//{pid}:{cmd}; show
	// "Terminal › sh" instead of the URI split on slashes (which showed
	// "term: › ~ › … › 12345: › bin › sh").
	if segs, ok := terminalBreadcrumbs(path); ok {
		m.breadcrumbs = append(m.breadcrumbs, segs...)
		if len(prev) == 0 {
			m.applyLayout()
		}
		return
	}
	// Make the path repository-relative when the file lives under cwd.
	if cwd, err := m.rootDir(); err == nil {
		if rel, err := filepath.Rel(cwd, path); err == nil && !strings.HasPrefix(rel, "..") {
			path = rel
		}
	}
	for _, seg := range strings.Split(path, string(filepath.Separator)) {
		if seg == "" || seg == "." {
			continue
		}
		m.breadcrumbs = append(m.breadcrumbs, seg)
	}
	// applyLayout is needed when we toggle the strip's visibility so the
	// editor pane height stays consistent.
	if (len(prev) == 0) != (len(m.breadcrumbs) == 0) {
		m.applyLayout()
	}
}

// scrollbarDebounce throttles diagnostic+linecount Lua queries fed into
// the overview ruler. 800ms is fast enough that markers feel live but
// won't compete with the editor's typing input.
const scrollbarDebounce = 800 * time.Millisecond

// maybeRefreshScrollbarMarkers fires off a single Lua call to gather
// per-line diagnostic positions plus total line count for the active
// buffer. Returns nil when the throttle window hasn't elapsed.
func (m *Model) maybeRefreshScrollbarMarkers() tea.Cmd {
	if m.nvim == nil {
		return nil
	}
	now := time.Now()
	if now.Sub(m.scrollbarLastFetch) < scrollbarDebounce {
		return nil
	}
	m.scrollbarLastFetch = now
	c := m.nvim
	return func() tea.Msg {
		marks, total, err := c.BufferDiagnosticsAndLines()
		if err != nil {
			return nil
		}
		return scrollbarMarkersMsg{Marks: marks, TotalLines: total}
	}
}

// stickyDebounce throttles sticky-context Lua queries. StateMsg fires on
// every cursor move / keystroke — without a throttle we'd hammer nvim with
// a synchronous Lua roundtrip per keystroke and the editor feels laggy.
const stickyDebounce = 1500 * time.Millisecond

// maybeRefreshStickyContext fires off a Lua call to find the enclosing
// `func` or `class` line above the cursor. Returns nil when nvim isn't
// attached OR when the last refresh was within stickyDebounce. The reply
// is delivered as stickyContextMsg.
//
// Implementation note: vim.fn.search('^\\s*\\(func\\|class\\|def\\)\\>',
// 'bWnc') from the cursor position returns the line number of the most
// recent matching line ABOVE the cursor (W=no wrap, n=no move, c=accept
// match at cursor). Empty result → no enclosing symbol → strip hidden.
func (m *Model) maybeRefreshStickyContext() tea.Cmd {
	if m.nvim == nil || m.gitDiffActive {
		return nil
	}
	now := time.Now()
	if now.Sub(m.stickyLastFetch) < stickyDebounce {
		return nil
	}
	m.stickyLastFetch = now
	c := m.nvim
	return func() tea.Msg {
		s, err := c.EvalLuaString(stickyContextLua)
		if err != nil {
			return stickyContextMsg{Signature: ""}
		}
		return stickyContextMsg{Signature: strings.TrimSpace(s)}
	}
}

// stickyContextLua finds the enclosing func / class line. It looks back at
// most 2000 lines and gives up after 50 ms: a backward search over a
// 1-million-line log blocked nvim for ~0.3 s on every refresh. The line
// comes back cut to 300 bytes (a minified file can match).
const stickyContextLua = `
	local pat = [[^\s*\(func\|class\|def\|interface\|type\|impl\|struct\)\>]]
	local stop = math.max(1, vim.fn.line('.') - 2000)
	local lnum = vim.fn.search(pat, 'bWnc', stop, 50)
	if lnum == 0 then return '' end
	local line = vim.api.nvim_buf_get_lines(0, lnum-1, lnum, false)[1] or ''
	return line:sub(1, 300)
`

// saveDetail returns the secondary line shown in the post-save toast:
// "<basename> — <N>L, <B>B written". Falls back to just the basename on
// stat / read error.
func saveDetail(path string) string {
	base := filepath.Base(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return base
	}
	bytes := len(data)
	lines := 0
	for _, b := range data {
		if b == '\n' {
			lines++
		}
	}
	if bytes > 0 && (bytes == 0 || data[bytes-1] != '\n') {
		lines++
	}
	return fmt.Sprintf("%s - %dL, %dB written", base, lines, bytes)
}

// terminalBreadcrumbs maps a terminal buffer name (term://{cwd}//{pid}:{cmd})
// to the segments "Terminal", "<command name>". ok is false for other paths.
func terminalBreadcrumbs(path string) (segs []string, ok bool) {
	if !strings.HasPrefix(path, "term://") {
		return nil, false
	}
	cmd := path
	if i := strings.LastIndex(cmd, "//"); i >= 0 {
		cmd = cmd[i+2:]
	}
	if _, after, found := strings.Cut(cmd, ":"); found {
		cmd = after
	}
	if f := strings.Fields(cmd); len(f) > 0 {
		cmd = filepath.Base(f[0])
	}
	if cmd == "" || cmd == "." || cmd == "/" {
		return []string{"Terminal"}, true
	}
	return []string{"Terminal", cmd}, true
}

// sessionRestoreLua builds the Lua chunk that reopens the last session's
// files in ONE call instead of N synchronous :edit commands (each :edit
// fires BufEnter / BufRead / syntax / LSP attach + a redraw, which flickered).
// The chunk:
//   - opens all inactive buffers under `noautocmd`,
//   - sets each buffer's cursor in-place,
//   - then does a single normal `:edit <active>` so LSP / syntax attach
//     fire for the active buffer only.
//
// nvim setup finishes (ReadyMsg) a second or two after the UI is usable,
// so the user may already have opened a file or the terminal panel. Then
// the chunk only adds the session's files to the buffer list (:badd) and
// changes no window, buffer or cursor. It used to `:edit` the old active
// file into whatever window was current: the file the user had just opened
// was replaced, or the file landed inside the terminal panel (found by the
// e2e suite).
func sessionRestoreLua(open []string, active string, cursors map[string][2]int) string {
	payload := struct {
		Open    []string          `json:"open"`
		Active  string            `json:"active"`
		Cursors map[string][2]int `json:"cursors"`
	}{Open: open, Active: active, Cursors: cursors}
	b, _ := json.Marshal(payload)
	return `local p = vim.json.decode([==[` + string(b) + `]==])
if type(p) ~= 'table' then return end
local busy = vim.bo.buftype ~= ''
for _, b in ipairs(vim.api.nvim_list_bufs()) do
  if vim.bo[b].buflisted and vim.bo[b].buftype == '' and vim.api.nvim_buf_get_name(b) ~= '' then
    busy = true
  end
end
if busy then
  for _, path in ipairs(p.open or {}) do
    if path ~= '' then pcall(vim.cmd, 'silent! badd ' .. vim.fn.fnameescape(path)) end
  end
  return
end
local active = p.active or ''
local cursors = p.cursors or {}
for _, path in ipairs(p.open or {}) do
  if path ~= active and path ~= '' then
    pcall(vim.cmd, 'silent! noautocmd edit ' .. vim.fn.fnameescape(path))
  end
end
for path, pos in pairs(cursors) do
  if path ~= '' and type(pos) == 'table' and (pos[1] or 0) > 0 then
    local col = math.max(pos[2] or 1, 1)
    pcall(vim.cmd, string.format('silent! noautocmd buffer %s | call cursor(%d, %d)',
      vim.fn.fnameescape(path), pos[1], col))
  end
end
if active ~= '' then
  pcall(vim.cmd, 'silent! edit ' .. vim.fn.fnameescape(active))
  local pos = cursors[active]
  if type(pos) == 'table' and (pos[1] or 0) > 0 then
    local col = math.max(pos[2] or 1, 1)
    pcall(vim.fn.cursor, pos[1], col)
  end
end
`
}

// showSidebarView makes v the sidebar view, shows the sidebar, and starts
// what the view needs on its first open (test discovery, the databases and
// Itermoc lists, the runs list).
func (m *Model) showSidebarView(v activity.View) tea.Cmd {
	m.activity.SetActive(v)
	if !m.showExp {
		m.showExp = true
		m.applyLayout()
	}
	switch v {
	case activity.ViewTests: // Group E: discover on first open
		if cmd, ok := m.featureGate(features.Testing); !ok { // features.go
			return cmd
		}
		return m.ensureTestsDiscovered()
	case activity.ViewDatabases:
		return m.revealDatabasesView(false)
	case activity.ViewItermoc:
		return m.revealItermocView(false, "")
	case activity.ViewRuns:
		return m.revealRuns(false)
	case activity.ViewWorkflows:
		return m.revealWorkflows(false)
	}
	return nil
}
