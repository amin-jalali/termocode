package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/amin-jalali/termocode/internal/agents"
	"github.com/amin-jalali/termocode/internal/cfgfile"
	"github.com/amin-jalali/termocode/internal/keymap"
	"github.com/amin-jalali/termocode/internal/prompt"
	"github.com/amin-jalali/termocode/internal/search"
	"github.com/amin-jalali/termocode/internal/toast"
)

// settingsConfig is the persisted shape of ~/.config/termocode/config.json.
// The "theme" key is preserved verbatim (read-modify-write) so the
// settings UI never clobbers the user's color choice. New entries can be
// appended without breaking older binaries — json.Unmarshal silently
// ignores unknown keys and missing keys retain the zero value.
//
// Pointer fields keep "value not set" distinct from "value is the zero
// default". A bool *true is meaningful; a missing key remains nil so the
// caller can apply a sane fallback (e.g. tab_size defaults to 4, not 0).
type settingsConfig struct {
	Notifications *bool  `json:"notifications,omitempty"`
	Theme         string `json:"theme,omitempty"`
	FontDelta     *int   `json:"font_delta,omitempty"`
	AutoSave      *bool  `json:"auto_save,omitempty"`
	WordWrap      *bool  `json:"word_wrap,omitempty"`
	ShowHidden    *bool  `json:"show_hidden,omitempty"`
	// KeyHints: the popup after a leader key (key_hints.go); nil = on.
	KeyHints *bool `json:"key_hints,omitempty"`
	TabSize  *int  `json:"tab_size,omitempty"`
	// SearchMaxResults caps Find-in-Files results (0 = unlimited).
	SearchMaxResults *int `json:"search_max_results,omitempty"`
	// Display (display_settings.go). "" means auto.
	Icons      string `json:"icons,omitempty"`
	Animations string `json:"animations,omitempty"`
	Images     string `json:"images,omitempty"`
	// MouseHover: "off" keeps button-only mouse tracking (file only).
	MouseHover string `json:"mouse_hover,omitempty"`
	// TerminalSkipShell adds ("Name") or removes ("-Name") actions whose
	// keys skip the focused terminal and reach termocode (default: Quit).
	TerminalSkipShell []string `json:"terminal_skip_shell,omitempty"`
	// PersistentSession: "auto" (on over SSH), "on" or "off" ("" = auto).
	// cmd/termocode reads it before the UI starts.
	PersistentSession string `json:"persistent_session,omitempty"`
	// AutoReconnect: a client whose link dropped attaches again by itself
	// (nil = true). cmd/termocode reads it before the UI starts.
	AutoReconnect *bool `json:"auto_reconnect,omitempty"`
	// DashboardLogo: "text", "image" or "off" ("" = text).
	DashboardLogo string `json:"dashboard_logo,omitempty"`
	// RTL: who lays out right-to-left text: "auto", "termocode",
	// "terminal" or "off" ("" = auto; ai_rtl.go).
	RTL string `json:"rtl,omitempty"`
	// First-run setup card (setup_card.go). Done = the user finished it,
	// Dismissed = hidden with "Hide"; either keeps it off the Welcome
	// page until "Setup: Show Setup Card". Settled lists the steps the
	// user answered on the card ("icons", "ai", "theme").
	SetupDone          *bool    `json:"setup_done,omitempty"`
	SetupDismissed     *bool    `json:"setup_dismissed,omitempty"`
	SetupSettled       []string `json:"setup_settled,omitempty"`
	ContainersSections []string `json:"containers_sections,omitempty"`
	ContainersEngine   string   `json:"containers_engine,omitempty"`
	// SecretStore is the secret store backend: "auto" (OS keyring, else
	// the encrypted file), "keyring", "age" or "plain" ("" = auto;
	// secrets_ui.go). SecretLockMinutes is the idle auto-lock (0 = never;
	// stored only, the timer is SS-8).
	SecretStore       string `json:"secret_store,omitempty"`
	SecretLockMinutes *int   `json:"secret_lock_minutes,omitempty"`
	// MCPServer: termocode as an MCP server for outside agents: "auto",
	// "on" or "off" ("" = auto; mcp_serve_run.go). File only.
	MCPServer string `json:"mcp_server,omitempty"`
	// MCPServerAutoApprove: the "Always allow" answers on an outside
	// agent's card, client name → tool names (mcp_serve_allow.go). File
	// only; separate from ai_auto_approve.
	MCPServerAutoApprove map[string][]string `json:"mcp_server_auto_approve,omitempty"`
	// AgentTranscripts: "read" lets termocode read the Claude Code /
	// Codex session files (chat view, history, search); "off" or "" =
	// never (agent_transcripts.go, owner decision D1). File only.
	AgentTranscripts string `json:"agent_transcripts,omitempty"`
	// AgentAutoContinue: after an outside agent's usage limit resets,
	// type "continue" once into its tab (agent_limit.go, AGX-11). Off by
	// default; File only.
	AgentAutoContinue *bool `json:"agent_auto_continue,omitempty"`
	// AgentGoalMaxTokens: the token cap of a check loop (agent_goal.go,
	// CMP-19). 0 / unset = no token cap. File only.
	AgentGoalMaxTokens *int `json:"agent_goal_max_tokens,omitempty"`
	// AgentAccounts: agent id → account labels (agent_accounts.go,
	// AGX-13). Labels only; each has its own config folder. File only.
	AgentAccounts map[string][]string `json:"agent_accounts,omitempty"`
	// AgentAccountSwap: allow Agent: Swap Sign-In Account… to replace the CLI's
	// own sign-in file (agent_swap.go, AGX-14). Off by default; File only.
	AgentAccountSwap bool `json:"agent_account_swap,omitempty"`
	// AgentProfiles: agent id → launch profiles (model, mode, env;
	// agent_profiles.go, CMP-21). File only.
	AgentProfiles map[string][]agents.LaunchProfile `json:"agent_profiles,omitempty"`
	// AgentHibernateMinutes: stop a Claude Code / Codex tab idle this
	// long, resume it on return (agent_hibernate.go, AGX-15). 0 / unset
	// = off. File only.
	AgentHibernateMinutes *int `json:"agent_hibernate_minutes,omitempty"`
	// The web panel (ADR 0020, web_settings.go). File only; the AI can
	// never change them, project files never set them.
	WebPanel       string `json:"web_panel,omitempty"`
	WebPort        *int   `json:"web_port,omitempty"`
	WebListen      string `json:"web_listen,omitempty"`
	WebRequireTOTP *bool  `json:"web_require_totp,omitempty"`
	WebAppKeyLogin *bool  `json:"web_app_key_login,omitempty"`
	WebIdleMinutes *int   `json:"web_idle_minutes,omitempty"`
	WebMaxHours    *int   `json:"web_max_hours,omitempty"`
	WebOpenBrowser *bool  `json:"web_open_browser,omitempty"`
	WebMaxViewers  *int   `json:"web_max_viewers,omitempty"`
	// WebPush: "off" sends no push to a phone (CMP-47, web_push.go).
	WebPush string `json:"web_push,omitempty"`
	// WebPushDetail: what a phone push says (MOB-30, web_push.go).
	WebPushDetail string `json:"web_push_detail,omitempty"`
	WebPhone      string `json:"web_phone,omitempty"` // MOB-31
	// WebRelay: the relay's https address (ADR 0022, web_relay.go). File only.
	WebRelay string `json:"web_relay,omitempty"`
	// WebApproveOnLaptop: a web action that needs a confirm waits for a
	// card on the laptop, as before 2026-11-08 (web_ask.go). File only.
	WebApproveOnLaptop *bool `json:"web_approve_on_laptop,omitempty"`
	// The door (MOB-56): projects open at once from a phone, and the idle
	// stop of a project the phone opened headless. File only.
	WebProjectsMax        *int `json:"web_projects_max,omitempty"`
	WebProjectIdleMinutes *int `json:"web_project_idle_minutes,omitempty"`
	// Blame (git_blame_view.go). File only; the palette toggles write them.
	GitInlineBlame      *bool `json:"git_inline_blame,omitempty"`
	GitStatusBlame      *bool `json:"git_status_blame,omitempty"`
	GitBlameIgnoreWS    *bool `json:"git_blame_ignore_whitespace,omitempty"`
	GitBlameDetectMoves *bool `json:"git_blame_detect_moves,omitempty"`
	GitLineLens         *bool `json:"git_line_lens,omitempty"` // git_line_lens.go
}

// settingsConfigPath returns the absolute path to config.json. We don't
// reuse theme.ConfigPath() at the import level because that would create
// an awkward dependency cycle once the settings UI is wired into the
// toast system; the rule is "this is the same file theme uses, do not
// introduce a second one".
func settingsConfigPath() (string, error) {
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, "termocode", "config.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "termocode", "config.json"), nil
}

// ConfigFontDelta returns the "font_delta" value from config.json, or nil
// when it is not set. cmd/termocode reads it before the TUI starts.
func ConfigFontDelta() *int {
	return loadSettings().FontDelta
}

// ConfigPersistentSession returns the "persistent_session" value from
// config.json ("" = auto). cmd/termocode reads it before the TUI starts.
func ConfigPersistentSession() string {
	return loadSettings().PersistentSession
}

// ConfigAutoReconnect returns the "auto_reconnect" value from config.json
// (default true). cmd/termocode reads it before the UI starts.
func ConfigAutoReconnect() bool {
	if v := loadSettings().AutoReconnect; v != nil {
		return *v
	}
	return true
}

// loadSettings reads config.json. Missing/corrupt = empty struct.
func loadSettings() settingsConfig {
	path, err := settingsConfigPath()
	if err != nil {
		return settingsConfig{}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return settingsConfig{}
		}
		return settingsConfig{}
	}
	var cfg settingsConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		return settingsConfig{}
	}
	return cfg
}

// saveSettings writes the current settings struct to config.json,
// merging into whatever's already on disk (so the theme key set by
// theme.SaveThemeID stays intact even if it isn't represented in our
// struct because of a version skew). Unknown JSON keys in the existing
// file are passed through unchanged via a generic map first, then
// overlaid with the typed values.
func saveSettings(cfg settingsConfig) error {
	path, err := settingsConfigPath()
	if err != nil {
		return err
	}
	return cfgfile.Update(path, func(merged map[string]any) error {
		if cfg.Theme != "" {
			merged["theme"] = cfg.Theme
		}
		if cfg.FontDelta != nil {
			merged["font_delta"] = *cfg.FontDelta
		}
		if cfg.Notifications != nil {
			merged["notifications"] = *cfg.Notifications
		}
		if cfg.AutoSave != nil {
			merged["auto_save"] = *cfg.AutoSave
		}
		if cfg.WordWrap != nil {
			merged["word_wrap"] = *cfg.WordWrap
		}
		if cfg.ShowHidden != nil {
			merged["show_hidden"] = *cfg.ShowHidden
		}
		if cfg.KeyHints != nil {
			merged["key_hints"] = *cfg.KeyHints
		}
		if cfg.TabSize != nil {
			merged["tab_size"] = *cfg.TabSize
		}
		if cfg.SearchMaxResults != nil {
			merged["search_max_results"] = *cfg.SearchMaxResults
		}
		if cfg.AutoReconnect != nil {
			merged["auto_reconnect"] = *cfg.AutoReconnect
		}
		if cfg.SetupDone != nil {
			merged["setup_done"] = *cfg.SetupDone
		}
		if cfg.SetupDismissed != nil {
			merged["setup_dismissed"] = *cfg.SetupDismissed
		}
		if cfg.SetupSettled != nil {
			merged["setup_settled"] = cfg.SetupSettled
		}
		if cfg.ContainersSections != nil {
			merged["containers_sections"] = cfg.ContainersSections
		}
		for k, v := range map[string]string{"containers_engine": cfg.ContainersEngine, "icons": cfg.Icons, "animations": cfg.Animations, "images": cfg.Images, "persistent_session": cfg.PersistentSession, "dashboard_logo": cfg.DashboardLogo, "rtl": cfg.RTL} {
			if v != "" {
				merged[k] = v
			}
		}
		return nil
	})
}

// settingsRow describes one editable setting for the settings UI.
type settingsRow struct {
	ID    string // stable id used in picker.Item.ID
	Label string // human-readable name shown in the picker
	Kind  string // "string", "int", "bool"
	// Docs: Default is the value used when the key is missing from
	// config.json; Desc is the one-line help for docs/reference/settings.md.
	Default string
	Desc    string
}

// settingsRows is the canonical list of settings the UI exposes. Order is
// the row order in the picker.
var settingsRows = []settingsRow{
	{ID: "setting-theme", Label: "theme", Kind: "string", Default: "vscode-dark-plus",
		Desc: "Color theme ID. Same as Preferences: Color Theme."},
	{ID: "setting-notifications", Label: "notifications", Kind: "bool", Default: "true", Desc: "Notify when AI work ends or needs input while the terminal is not focused. Uses the terminal over SSH, or a local desktop helper."},
	{ID: "setting-icons", Label: "icons", Kind: "enum", Default: "auto",
		Desc: "Icon set: nerd (Nerd Font glyphs), unicode (plain symbols), ascii, or auto (nerd when the terminal bundles Nerd symbols — WezTerm, Ghostty, kitty — or its font setting is a Nerd Font — GNOME Terminal profile, Alacritty, foot; ascii on TERM=linux or a non-UTF-8 locale; else unicode). TERMOCODE_ICON_MODE wins over it."},
	{ID: "setting-animations", Label: "animations", Kind: "enum", Default: "auto",
		Desc: "Overlay / toast / list animations: on, off, or auto (off over SSH and when the terminal is not truecolor). The editor text itself never animates."},
	{ID: "setting-images", Label: "images", Kind: "enum", Default: "auto",
		Desc: "Inline images (image preview, dashboard logo, Markdown preview): kitty, sixel, blocks (coloured half-blocks, works everywhere with colour), off, or auto (probe the terminal; blocks inside tmux without allow-passthrough)."},
	{ID: "setting-dashboard-logo", Label: "dashboard_logo", Kind: "enum", Default: "text",
		Desc: "The TERMOCODE wordmark on the Welcome page: text (half-blocks, works everywhere), image (a kitty / sixel picture; needs images on), or off. A short window shows a one-line text wordmark instead, so the page fits."},
	{ID: "setting-font-delta", Label: "font_delta", Kind: "int", Default: "0",
		Desc: "Font size change (points) asked of the terminal at launch and undone on exit; 0 turns it off. Works only in kitty with allow_remote_control on; other terminals (iTerm2, WezTerm, Ghostty, GNOME, Windows Terminal …) have no way to do it, so use their zoom (Ctrl+-). TERMOCODE_FONT_DELTA wins over it."},
	{ID: "setting-auto-save", Label: "auto_save", Kind: "bool", Default: "false",
		Desc: "Save files automatically after edits."},
	{ID: "setting-word-wrap", Label: "word_wrap", Kind: "bool", Default: "false",
		Desc: "Soft-wrap long lines in the editor."},
	{ID: "setting-show-hidden", Label: "show_hidden", Kind: "bool", Default: "false",
		Desc: "Show dot-files in the explorer."},
	{ID: "setting-key-hints", Label: "key_hints", Kind: "bool", Default: "true",
		Desc: "Show a small popup of the next keys when you press the leader key in the editor and wait a moment. Esc closes it."},
	{ID: "setting-tab-size", Label: "tab_size", Kind: "int", Default: "4",
		Desc: "Indent width in spaces (1-16). Sets tabstop and shiftwidth."},
	{ID: "setting-search-max-results", Label: "search_max_results", Kind: "int", Default: strconv.Itoa(search.DefaultMaxResults),
		Desc: "Most results Find in Files shows. 0 means no limit."},
	{ID: "setting-persistent-session", Label: "persistent_session", Kind: "enum", Default: "auto",
		Desc: "Run the editor in a background session that survives a dropped connection; run termocode again in the same folder to get it back: on, off, or auto (on over SSH, off locally and inside tmux / screen). Applies the next time termocode starts; --no-session wins over it."},
	{ID: "setting-auto-reconnect", Label: "auto_reconnect", Kind: "bool", Default: "true",
		Desc: "When the connection to a persistent session drops (network change, Wi-Fi switch, sleep), keep the screen and attach again by itself, also after `termocode ssh` restarts ssh. Keys typed while offline are not sent. Applies the next time termocode starts."},
}

// findSettingsRow looks up a row by ID. Returns the zero value + false on
// miss.
func findSettingsRow(id string) (settingsRow, bool) {
	for _, r := range settingsRows {
		if r.ID == id {
			return r, true
		}
	}
	return settingsRow{}, false
}

// openSettingsPicker pops the dedicated Settings overlay. Unlike the
// universal picker (used for files, themes, snippets, …) Settings has its
// own structured layout: header + grouped rows + aligned label/value, see
// settings_modal.go for the renderer. Row data still comes from
// settingsRows so adding a new setting only requires touching that list.
func (m *Model) openSettingsPicker() tea.Cmd {
	m.settingsModal = newSettingsModal()
	m.settingsModal.SetSize(m.w, m.h)
	m.settingsModalOpen = true
	// Close any picker that might be lingering open so we don't double-render.
	m.pickerOpen = false
	return nil
}

// currentSettingValue returns the human-readable representation of a
// setting's current value, used as the picker row hint.
func currentSettingValue(r settingsRow, cfg settingsConfig) string {
	if v, ok := featureSettingValue(r.ID); ok { // features.go
		return v
	}
	if v, ok := aiSettingValue(r.ID); ok { // Group A
		return v
	}
	if v, ok := displaySettingValue(r.ID, cfg); ok {
		return v
	}
	switch r.ID {
	case "setting-notifications":
		if cfg.Notifications == nil {
			return "true"
		}
		return strconv.FormatBool(*cfg.Notifications)
	case "setting-theme":
		if cfg.Theme == "" {
			return r.Default // Docs: default lives in settingsRows
		}
		return cfg.Theme
	case "setting-font-delta":
		if cfg.FontDelta == nil {
			return r.Default
		}
		return strconv.Itoa(*cfg.FontDelta)
	case "setting-auto-save":
		if cfg.AutoSave == nil {
			return r.Default
		}
		return strconv.FormatBool(*cfg.AutoSave)
	case "setting-word-wrap":
		if cfg.WordWrap == nil {
			return r.Default
		}
		return strconv.FormatBool(*cfg.WordWrap)
	case "setting-show-hidden":
		if cfg.ShowHidden == nil {
			return r.Default
		}
		return strconv.FormatBool(*cfg.ShowHidden)
	case "setting-key-hints":
		return strconv.FormatBool(keyHintsEnabled(cfg))
	case "setting-tab-size":
		if cfg.TabSize == nil {
			return r.Default
		}
		return strconv.Itoa(*cfg.TabSize)
	case "setting-search-max-results":
		return strconv.Itoa(searchMaxResults(cfg))
	case "setting-auto-reconnect":
		if cfg.AutoReconnect == nil {
			return r.Default
		}
		return strconv.FormatBool(*cfg.AutoReconnect)
	}
	return ""
}

// onSettingsRowSelected opens a prompt for the chosen row's new value.
// The prompt's submit handler is dispatched via promptKindSetting.
func (m *Model) onSettingsRowSelected(id string) tea.Cmd {
	row, ok := findSettingsRow(id)
	if !ok {
		return nil
	}
	cfg := loadSettings()
	current := currentSettingValue(row, cfg)
	if row.Kind == "enum" {
		return m.openSettingChoicePicker(row, current)
	}
	if row.ID == "setting-theme" {
		return m.openThemePicker()
	}
	hint := row.Label
	switch row.Kind {
	case "bool":
		hint += " (true / false)"
	case "int":
		hint += " (integer)"
	case "number":
		hint += " (number)"
	}
	m.prompt = prompt.New("Setting", hint+":", current)
	m.prompt.SetSize(m.w, m.h)
	m.promptOpen = true
	m.promptKind = promptKindSetting
	m.settingPromptID = id
	return nil
}

// applySettingValue is invoked from handlePromptSubmit when the user
// confirms a new value for the active setting. Validates by Kind, persists
// to config.json, and applies live (calls the appropriate toggleX helper
// or runs an Ex command on nvim) so the user sees the change immediately.
func (m *Model) applySettingValue(value string) tea.Cmd {
	return m.applySetting(m.settingPromptID, value)
}

// applySetting validates, saves and applies one settings row (by row ID).
// The Settings UI and the AI's settings_set both use it.
func (m *Model) applySetting(id, value string) tea.Cmd {
	row, ok := findSettingsRow(id)
	if !ok {
		return nil
	}
	if cmd, ok := m.applyFeatureSetting(row.ID, value); ok { // features.go
		return cmd
	}
	if cmd, ok := m.applyAISetting(row.ID, value); ok { // Group A
		return cmd
	}
	if cmd, ok := m.applyDisplaySetting(row.ID, value); ok {
		return cmd
	}
	cfg := loadSettings()
	var toastCmd tea.Cmd
	switch row.ID {
	case "setting-notifications":
		return m.applyNotificationSetting(value)
	case "setting-theme":
		// Validate the theme exists before persisting; otherwise the
		// next launch would silently fall back to the default and the
		// user wouldn't know why their choice was rejected.
		// Lookup uses the same package the picker does.
		m.applyTheme(value) // applyTheme is best-effort: bad ids fall back to the default and the user sees stale palette.
		cfg.Theme = value
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		m.toast, toastCmd = m.toast.PushDetail(toast.Info, "theme", value)
	case "setting-font-delta":
		n, err := strconv.Atoi(value)
		if err != nil {
			m.toast, toastCmd = m.toast.Push(toast.Errr, "font_delta: not an integer")
			return toastCmd
		}
		cfg.FontDelta = &n
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		m.toast, toastCmd = m.toast.Push(toast.Info, fmt.Sprintf("font_delta = %d (restart to apply)", n))
	case "setting-auto-save":
		b, err := parseBoolLoose(value)
		if err != nil {
			m.toast, toastCmd = m.toast.Push(toast.Errr, "auto_save: expected true/false")
			return toastCmd
		}
		cfg.AutoSave = &b
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		// Drive the existing toggle helper to keep state in sync. Only
		// flip if we'd actually change m.autoSaveOn — toggleAutoSave
		// inverts unconditionally.
		if m.autoSaveOn != b {
			return m.toggleAutoSave()
		}
		m.toast, toastCmd = m.toast.Push(toast.Info, fmt.Sprintf("auto_save = %v", b))
	case "setting-word-wrap":
		b, err := parseBoolLoose(value)
		if err != nil {
			m.toast, toastCmd = m.toast.Push(toast.Errr, "word_wrap: expected true/false")
			return toastCmd
		}
		cfg.WordWrap = &b
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		m.setWrapAll(b)
		m.toast, toastCmd = m.toast.Push(toast.Info, fmt.Sprintf("word_wrap = %v", b))
	case "setting-show-hidden":
		b, err := parseBoolLoose(value)
		if err != nil {
			m.toast, toastCmd = m.toast.Push(toast.Errr, "show_hidden: expected true/false")
			return toastCmd
		}
		cfg.ShowHidden = &b
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		// Sync explorer state via the existing toggle.
		if m.explorer.HiddenShown() != b {
			return m.toggleHiddenFiles()
		}
		m.toast, toastCmd = m.toast.Push(toast.Info, fmt.Sprintf("show_hidden = %v", b))
	case "setting-auto-reconnect":
		b, err := parseBoolLoose(value)
		if err != nil {
			m.toast, toastCmd = m.toast.Push(toast.Errr, "auto_reconnect: expected true/false")
			return toastCmd
		}
		cfg.AutoReconnect = &b
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		m.toast, toastCmd = m.toast.Push(toast.Info, fmt.Sprintf("auto_reconnect = %v (applies the next time termocode starts)", b))
	case "setting-key-hints":
		b, err := parseBoolLoose(value)
		if err != nil {
			m.toast, toastCmd = m.toast.Push(toast.Errr, "key_hints: expected true/false")
			return toastCmd
		}
		cfg.KeyHints = &b
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		m.setKeyHints(b)
		m.toast, toastCmd = m.toast.Push(toast.Info, fmt.Sprintf("key_hints = %v", b))
	case "setting-tab-size":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 16 {
			m.toast, toastCmd = m.toast.Push(toast.Errr, "tab_size: expected integer 1..16")
			return toastCmd
		}
		cfg.TabSize = &n
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		if m.nvim != nil {
			_ = m.nvim.Command(fmt.Sprintf("set tabstop=%d shiftwidth=%d", n, n))
		}
		m.toast, toastCmd = m.toast.Push(toast.Info, fmt.Sprintf("tab_size = %d", n))
		// Refresh the status bar's indent chip now: changing an option may
		// not redraw anything.
		toastCmd = tea.Batch(toastCmd, m.fetchStateCmd())
	case "setting-search-max-results":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			m.toast, toastCmd = m.toast.Push(toast.Errr, "search_max_results: expected integer ≥ 0 (0 = unlimited)")
			return toastCmd
		}
		cfg.SearchMaxResults = &n
		if err := saveSettings(cfg); err != nil {
			m.toast, toastCmd = m.toast.PushDetail(toast.Errr, "Settings error", err.Error())
			return toastCmd
		}
		// Read fresh on every search — nothing to apply live.
		m.toast, toastCmd = m.toast.Push(toast.Info, fmt.Sprintf("search_max_results = %d", n))
	}
	return toastCmd
}

// parseBoolLoose accepts the obvious truthy/falsy spellings users might
// type — strconv.ParseBool would reject "yes" / "no" / "on" / "off".
func parseBoolLoose(s string) (bool, error) {
	switch s {
	case "true", "True", "TRUE", "1", "yes", "y", "on":
		return true, nil
	case "false", "False", "FALSE", "0", "no", "n", "off":
		return false, nil
	}
	return false, fmt.Errorf("unrecognised bool: %q", s)
}

// applyStartupSettings reads config.json and applies any per-launch
// settings (auto_save, word_wrap, show_hidden, tab_size) at startup.
// Theme is already handled by theme.LoadAndApply(); font_delta is read
// before the TUI even starts (cmd/termocode/main.go via ConfigFontDelta), so we don't
// re-apply it here. Best-effort — failures are logged but never block
// startup.
func (m *Model) applyStartupSettings() {
	cfg := loadSettings()
	m.skipShell = keymap.SkipShellSet(cfg.TerminalSkipShell)
	// The toggles below push a toast; at startup they apply silently.
	quiet := m.toast
	defer func() { m.toast = quiet }()
	if cfg.AutoSave != nil && *cfg.AutoSave && !m.autoSaveOn {
		_ = m.toggleAutoSave()
	}
	if m.nvim != nil {
		// Called on nvim.ReadyMsg. Applied silently — no "Word wrap
		// enabled" toast on every launch. word_wrap defaults to off (nvim's
		// own default is on, which split long lines mid-word whenever a
		// side panel narrowed the editor). When it is on, wrap at word
		// boundaries and keep the indent of wrapped lines.
		_ = m.nvim.Command("set linebreak breakindent")
		if cfg.WordWrap != nil && *cfg.WordWrap {
			_ = m.nvim.Command("set wrap")
		} else {
			_ = m.nvim.Command("set nowrap")
		}
		// A file shown again in a window gets the window options it had
		// last time (nvim remembers them per buffer), so a word_wrap
		// change did not reach files already open in other tabs. Apply the
		// global value whenever a file enters a window.
		_ = m.nvim.ExecLua(`vim.api.nvim_create_augroup('TermocodeWordWrap', { clear = true })
vim.api.nvim_create_autocmd('BufWinEnter', {
  group = 'TermocodeWordWrap',
  callback = function()
    if vim.bo.buftype == '' then vim.wo.wrap = vim.go.wrap end
  end,
})`)
	}
	if cfg.ShowHidden != nil && *cfg.ShowHidden && !m.explorer.HiddenShown() {
		_ = m.toggleHiddenFiles()
	}
	if cfg.TabSize != nil && *cfg.TabSize > 0 && m.nvim != nil {
		// setglobal: new buffers inherit it, but EditorConfig's buffer-local
		// values still win for the files it covers.
		_ = m.nvim.Command(fmt.Sprintf("setglobal tabstop=%d shiftwidth=%d", *cfg.TabSize, *cfg.TabSize))
	}
}

// setWrapAll turns wrap on or off in every file window and in the global
// value, so files opened later follow it too (a :setlocal only changed the
// current window). Terminal and other special windows keep theirs. Used by
// the word_wrap setting and the Toggle Word Wrap command.
func (m *Model) setWrapAll(on bool) {
	if m.nvim == nil {
		return
	}
	_ = m.nvim.ExecLuaArgs(`local on = ...
		vim.go.wrap = on
		for _, w in ipairs(vim.api.nvim_list_wins()) do
			if vim.bo[vim.api.nvim_win_get_buf(w)].buftype == '' then
				vim.wo[w].wrap = on
			end
		end`, on)
}
