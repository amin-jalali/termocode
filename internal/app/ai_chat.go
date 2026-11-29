package app

import (
	"context"
	"fmt"
	"github.com/amin-jalali/termocode/internal/crash"
	"github.com/amin-jalali/termocode/internal/mcp"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/amin-jalali/termocode/internal/agentrun"
	"github.com/amin-jalali/termocode/internal/ai"
	"github.com/amin-jalali/termocode/internal/clock"
	"github.com/amin-jalali/termocode/internal/confirm"
	"github.com/amin-jalali/termocode/internal/picker"
	"github.com/amin-jalali/termocode/internal/toast"
)

// Streaming chat (Group A). A turn runs the tool agent on a goroutine;
// every agent event is sent over a channel as a tea.Msg and Update
// re-arms waitAIChat after each one. Messages carry the chat generation
// so a New Chat / Stop drops late events (the goroutine is drained, never
// leaked).

type aiChatEventMsg struct {
	gen uint64
	ev  ai.Event
	ch  chan tea.Msg
}

type aiChatConfirmMsg struct {
	gen   uint64
	tool  ai.Tool
	human string
	reply chan bool
	ch    chan tea.Msg
	// step is the title of the pipeline step that asks ("" in a plain
	// chat turn).
	step string
	// note is the approval policy's risk line (CMP-61; "": none).
	note string
}

type aiChatDoneMsg struct {
	gen uint64
	// run is the final event of a pipeline run (nil for a plain turn).
	run *agentrun.Event
	// stop is the reason a stop hook gives to go on ("" for none, CMP-59).
	stop string
	// turn is a plain turn's provider messages (agent.Run's), kept on its
	// user message (index user) in form (aiNativeFor).
	turn     []ai.Message
	user     int
	userText string
	form     string
}

// aiPendingConfirm is a tool call waiting for the user.
type aiPendingConfirm struct {
	tool  ai.Tool
	human string
	reply chan bool
}

func waitAIChat(ch chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

// aiChatSystemPrompt is the chat's own short rules. How to change the
// open file when the turn has no edit tools is in aiDoctrine.
const aiChatSystemPrompt = "Be concise and concrete.\n" +
	"For questions, answer in prose (short code snippets are fine). " +
	"To show data (lists, tables, status), prefer view_show with a spec from view_catalog over writing it out."

// aiWorkspaceRoot is the root the agent tools operate on.
func aiWorkspaceRoot() string {
	if cwd, err := procRootDir(); err == nil {
		return cwd
	}
	return "."
}

// aiChatHistory rebuilds the provider messages from the stored chat. The
// tool lines of a turn ("⚙ Create a.md → created a.md") go into that
// turn's assistant message, so after a step-limit pause "continue" knows
// what was done already.
func (m *Model) aiChatHistory(system string) []ai.Message {
	return m.aiChatHistoryN(system, len(m.aiS().conv.Messages))
}

// aiChatHistoryN is aiChatHistory of the first n stored messages. A
// pipeline run's step tool lines count as the turn's tools.
func (m *Model) aiChatHistoryN(system string, n int) []ai.Message {
	return m.aiChatHistoryWith(system, n, nil)
}

// aiChatHistoryWith is aiChatHistoryN where native (nil: none) gives the
// stored provider messages of the turn of user message i (nil: that turn
// is its one-line tool rows and text).
func (m *Model) aiChatHistoryWith(system string, n int, native func(i int) []ai.Message) []ai.Message {
	s := m.aiS()
	users, sum := 0, aiLastSummary(s.conv.Messages[:n])
	from := max(sum, 0)
	for i := range s.conv.Messages[from:n] {
		if s.conv.Messages[from+i].Role == ai.StoredUser {
			users++
		}
	}
	msgs := make([]ai.Message, 1, 2*users+4) // a user and an assistant message per turn
	msgs[0] = ai.Message{Role: ai.RoleSystem, Content: system}
	if sum >= 0 { // OMX-3: the summary stands for what came before
		msgs = ai.CompactedHistory(msgs[0], s.conv.Messages[sum].Summary, nil)
	}
	var tools, text []string // reused from turn to turn (the joins copy)
	flush := func() {
		t := ""
		if len(text) == 1 {
			t = strings.TrimSpace(text[0]) // the usual case: no join
		} else if len(text) > 1 {
			t = strings.TrimSpace(strings.Join(text, ""))
		}
		var c string
		switch {
		case len(tools) > 0 && t != "":
			c = "[tools I ran]\n" + strings.Join(tools, "\n") + "\n\n" + t
		case len(tools) > 0:
			c = "[tools I ran]\n" + strings.Join(tools, "\n")
		default:
			c = t
		}
		if c != "" {
			msgs = append(msgs, ai.Message{Role: ai.RoleAssistant, Content: c})
		}
		tools, text = tools[:0], text[:0]
	}
	kept := false // the turn's provider messages went in: skip its rows
	for j, sm := range s.conv.Messages[from:n] {
		if kept && sm.Role != ai.StoredUser {
			continue
		}
		switch sm.Role {
		case ai.StoredUser:
			flush()
			kept = false
			c := sm.Text
			if sm.Context != "" {
				c = sm.Context + "\n\n" + sm.Text
			}
			if sm.Note != "" { // the turn's open file, lessons and todos, as sent then
				c += "\n\n" + sm.Note
			}
			um := ai.Message{Role: ai.RoleUser, Content: c}
			if len(sm.Images) > 0 {
				if s.provider != nil && ai.SupportsImages(s.provider) {
					imgs, note := aiHistoryImages(sm.Images)
					um.Images = imgs
					if note != "" {
						um.Content = note + "\n\n" + um.Content
					}
				} else {
					um.Content = "(images not sent: provider has no image input: " + strings.Join(sm.Images, ", ") + ")\n\n" + um.Content
				}
			}
			msgs = append(msgs, um)
			if native != nil {
				if nm := native(from + j); len(nm) > 0 {
					msgs, kept = append(msgs, nm...), true
				}
			}
		case ai.StoredTool:
			if !aiForUserOnly(sm.Text) { // OMX-4, MCPX-38: for the user, not the model
				tools = append(tools, sm.Text)
			}
		case ai.StoredAssistant:
			for _, st := range sm.Steps {
				for _, l := range st.Tools {
					if !aiForUserOnly(l) {
						tools = append(tools, l)
					}
				}
			}
			text = append(text, sm.Text)
		}
	}
	flush()
	return msgs
}

// aiChatTools is every agent tool of a chat turn. The docs reference
// (AIToolCatalog, cmd/docgen) is built from this list too, so a new tool
// group goes here, with one appended line.
func (m *Model) aiChatTools(root string, call aiIDECaller) []ai.Tool {
	tools := m.aiChatToolsBy(root, call, aiRunCaller{})
	tools = append(tools, aiTodoTools(call)...)                  // OMX-7: the chat's todo list (not in run steps)
	tools = append(tools, m.aiChatSchedTools(call)...)           // CMP-43: the chat schedules itself (always asks)
	tools = append(tools, m.aiSessionTools()...)                 // OMX-21: old chats, read only
	tools = append(tools, aiTrackerTools(m.aiS().mcpProfile)...) // MOB-13: pin a read-only MCP call to the phone's Home
	tools = append(tools, aiParityTools(root, call)...)          // AI parity: tasks, chats, IDE ops, specs, prompts
	tools = append(tools, aiViewShowTools(m.viewRun)...)         // MOBUX-17: views built from a chat command (ai_view_show_tool.go)
	tools = append(tools, aiViewTools(call)...)                  // MOB-70: view_catalog and view_save (ai_view_tools.go); view_show is MOBUX-17's
	tools = append(tools, aiLibrarianTools()...)                 // CMP-91: outside repositories, read only
	return append(tools, aiChatDocTools(m.chatDocStore())...)    // CMP-94: the chat's docs
}

// aiChatToolsBy is aiChatTools for the steps of a run (c says which:
// agent_run_start knows how deep it is and the run's budget).
func (m *Model) aiChatToolsBy(root string, call aiIDECaller, c aiRunCaller) []ai.Tool {
	aws := m.aiWorkspaceAt(root) // a container workspace: its Host FS + Exec (RC-5)
	tools := append(ai.WorkspaceTools(aws), m.aiEditorTools()...)
	tools = aiAttributionTools(tools, root) // CMP-100: who is named on git_commit
	if aws.FS != nil {
		tools = aiSyncHostTools(tools, aws, call) // the IDE follows, the files stay in the container
	} else {
		tools = aiSyncTools(tools, root, call) // the IDE follows file / git changes
	}
	tools = append(tools, aiIDETools(root, call)...)
	// Group K2: settings, layout and IDE state.
	tools = append(tools, aiSettingsTools(root, call)...)
	// K3: the visible integrated terminal.
	tools = append(tools, aiTerminalTools(call)...)
	tools = append(tools, m.aiLSPTools(root, call)...)      // Group K5: LSP hover, symbols, rename, code actions
	tools = aiGitToolsFor(tools, root, call)                // Group K4 and git parity (ai_git_op.go)
	tools = append(tools, aiTasksTools(root, call)...)      // Group K6: tasks and tests
	tools = append(tools, aiWorktreeTools(root)...)         // WTX-12: worktrees_list, worktree_note; CMP-80: worktree_block
	tools = append(tools, aiCanvasTools(root, call)...)     // CMP-92: canvas_read, canvas_update (canvas_tools.go)
	tools = append(tools, aiAdminTools(root, call)...)      // Group K8: installers, extensions, workspace folders
	tools = append(tools, aiDebugTools(root, call)...)      // Group K7
	tools = append(tools, m.aiServicesTools(call)...)       // the Services view (ai_services_tools.go)
	tools = append(tools, m.aiContainersTools(call)...)     // CP-9: host containers (ai_containers_tools.go)
	tools = append(tools, aiKubeTools(call)...)             // G-K8S: Kubernetes, read only (ai_kube_tools.go)
	tools = append(tools, aiHelpTools()...)                 // U21: the built-in guide (ai_help_tools.go)
	tools = append(tools, aiItermocTools(call)...)          // AH-7: profiles, models, MCP services, outside agents (ai_itermoc_tools.go)
	tools = append(tools, m.aiItermocWriteTools(call)...)   // AH-8: switch, drafts, connect, access, start (ai_itermoc_write_tools.go)
	tools = append(tools, m.aiRaceTools(call)...)           // AGX-4: agent_race_start (agent_race_tool.go)
	tools = append(tools, m.aiSplitTools(call)...)          // CMP-4: the coordinator splits a goal between agents (agent_split.go)
	tools = append(tools, m.aiRaceModelTools(call)...)      // MOB-63: agent_race_models (agent_race_models.go)
	tools = append(tools, aiMCPAddTools()...)               // MCPX-37: propose an MCP server (ai_mcp_add_tool.go)
	tools = append(tools, m.aiAgentRunTools(call, c)...)    // G-API: agents start agent runs (ai_agent_run_tools.go)
	tools = append(tools, m.aiWorkflowTools(root, call)...) // WFX-9: workflows by chat (ai_workflow_tools.go)
	if m.aiReviewEdits() {                                  // Group R2: file changes become diffs to review
		tools = m.aiReviewTools(tools, root, call)
	}
	tools = append(tools, m.aiHTTPTools(root, call, tools)...) // HC-9: HTTP client
	tools = append(tools, aiDBTools(root, call)...)            // DB-5: the Databases view (ai_db_tools.go)
	tools = append(tools, m.aiAstGrepTool(root, call))         // OMX-28: structural search / rewrite
	tools = append(tools, codebaseSearchTool(root))            // CMP-69: search by meaning (codebase_search.go)
	tools = append(tools, aiSkillTools(root)...)               // OM-4: only when a skill is offered
	tools = append(tools, m.aiLookTool(root))                  // OMX-32: images (one extra request) and PDFs
	tools = append(tools, aiProofTool(root))                   // CMP-52: headless-browser screenshots as proof of work
	tools = append(tools, aiWebTools()...)                     // OMX-13: only when turned on
	tools = append(tools, m.aiImageTools(root, call)...)       // CMP-97: generate_image, only when turned on
	tools = append(tools, aiComputerTools(root)...)            // CMP-90: the desktop, only when turned on; always asks
	return aiRedactResults(tools)                              // known secrets (.env passwords, API keys) never reach the model
}

// sendAIChat appends a user message and starts a streamed agent turn.
// The active profile decides how: one step is the plain chat turn below
// (the default profile is exactly today's chat); more steps run as a
// pipeline (ai_runs.go).
func (m *Model) sendAIChat(text string) tea.Cmd {
	if m.aiS().acp == nil { // an ACP agent thread needs no provider (CMP-83)
		if c, ok := m.aiReady(); !ok {
			return c
		}
	}
	s := m.aiS()
	if s.streaming {
		return m.aiInfo("AI is still answering — Ctrl+C to stop")
	}
	if s.home.busy { // MOB-16: one AI turn at a time, the phone chat's too
		return m.aiInfo("The phone chat is answering — wait a moment or Ctrl+C to stop")
	}
	if !s.keep.pushing { // OMX-7: a message of the user starts a new keep-going chain
		s.keep = aiKeepGoingRun{}
	}
	s.keep.stepLimit, s.keep.stuck = false, false
	prof := s.activeProfile()
	if name := s.kwProfile; name != "" { // OMX-17: the keyword chip the user kept
		s.kwProfile = ""
		if p, ok := s.profiles.Get(name); ok {
			prof = p
		}
	}
	asked := text
	// "/done <message>" runs this one message with the until-done
	// profile; the active profile stays and the prefix is not stored.
	if rest, ok := strings.CutPrefix(text, aiDonePrefix); ok && strings.TrimSpace(rest) != "" {
		if p, ok := s.profiles.Get(ai.ProfileUntilDone); ok {
			prof, text = p, strings.TrimLeft(rest, " ")
		}
	}
	var promptErr error
	prof, promptErr = ai.ResolveFilePrompts(aiWorkspaceRoot(), prof)
	if promptErr != nil {
		return m.aiProfileProblem(prof.Name, promptErr)
	}
	if prof.Source == ai.ProfileSourceProject && m.aiProfileTrust(prof) != aiTrustUse {
		return m.askAIProfileTrust(prof, aiTrustAfterSend, asked) // F4: a repo's prompts are shown first
	}
	rules := ai.LoadProjectRules(aiWorkspaceRoot()) // OM-1: read once per turn
	if rules.Hash != "" && aiRulesTrust(rules) == aiTrustAsk {
		return m.askAIRulesTrust(rules, true, text) // a repo's rules file is shown first
	}
	if sk := aiLoadSkills(aiWorkspaceRoot()); sk.ProjectHash != "" && aiSkillsTrust(sk) == aiTrustAsk {
		return m.askAISkillsTrust(sk, true, text) // OM-4: a repo's skills are shown first
	}
	if hk := aiLoadHooks(aiWorkspaceRoot()); hk.ProjectHash != "" && aiHooksTrust(hk) == aiTrustAsk {
		return m.askAIHooksTrust(hk, true, text) // OMX-12: a repo's commands are shown first
	}
	s.takeTurnKeyword(text) // OMX-5: "think" / "ultrathink" (unless its chip was removed)
	if out, ok, problem := aiExpandChatCommand(aiWorkspaceRoot(), text); problem != "" {
		m.ai.input = []rune(asked)
		return m.aiInfo(problem)
	} else if ok {
		text = out // OMX-11: a /name command file
	}
	if s.turnRoot != "" { // a ship's fix in a plan run's worktree: one plain turn there
		if p, ok := s.profiles.Get(ai.ProfileDefault); ok {
			prof = p
		}
	}
	if s.acp == nil && s.turnRoot == "" && (len(prof.Steps) > 1 || prof.Planned() || prof.HasCLI()) { // a CLI step always runs as a run (CS-1)
		return m.startAIRun(text, prof, rules)
	}
	step := prof.Run("").Nodes[0]
	slotName, routeNote := step.Slot, ""
	slot, isACP := s.acpChatSlot() // CMP-83: the turn goes to the agent thread
	if !isACP {
		slotName, routeNote = s.aiRouteTurn(prof, step.Slot, text) // CMP-25: before the attachments are taken
		var err error
		if slot, err = s.resolveSlot(slotName); err != nil {
			return m.aiProfileProblem(prof.Name, err)
		}
	}
	root := aiWorkspaceRoot()
	if s.turnRoot != "" {
		root, s.turnRoot = s.turnRoot, ""
	}
	memBlock, lessons := m.aiMemoryTurn(root, text) // OM-2: before the attachments are taken
	chips := s.attachChips()
	preload := aiAttachGroups(s.attachments) // their tool groups load first
	ctxText, images := s.takeAttachments()
	if blk := aiRulesMentionBlock(rules, text, s.rulesInjector()); blk != "" { // CMP-82: #name rules
		ctxText = strings.TrimLeft(ctxText+"\n\n"+blk, "\n")
	}
	s.turnMsg = len(s.conv.Messages) // restore points key on the turn's user message
	model := slot.cfg.Model
	if model == s.cfg.Model {
		model = "" // the chat's own model: stored chats stay as they were
	}
	userIdx := len(s.conv.Messages) // the turn's provider messages are kept on it
	s.conv.Messages = append(s.conv.Messages,
		ai.StoredMessage{Role: ai.StoredUser, Text: text, Context: ctxText, Attached: chips, Images: images, Rules: aiRulesLabel(rules), Lessons: lessons})
	if routeNote != "" { // CMP-25: for the user, not the model
		s.conv.Messages = append(s.conv.Messages, ai.StoredMessage{Role: ai.StoredTool, Text: routeNote})
	}
	s.conv.Messages = append(s.conv.Messages, ai.StoredMessage{Role: ai.StoredAssistant, Model: model})
	s.scroll = 0

	s.chatGen++
	gen := s.chatGen
	ch := make(chan tea.Msg, 64)

	call := newAIIDECaller(gen, ch)
	fam := ai.ModelFamily(s.settings.ModelFamily, slot.cfg.Model)                                            // a few prompt lines (and a small model's tools) per family
	tools := aiFamilyTools(fam, m.aiGuardWrites(aiFilterTools(m.aiChatTools(root, call), step.Tools), root)) // write_file reads first
	if len(rules.Scoped) > 0 && aiRulesTrust(rules) == aiTrustUse {
		tools = aiRulesOnRead(tools, root, rules, s.rulesInjector())
	}
	autoRules := ""
	if rt := aiRuleTools(rules, s.rulesInjector()); len(rt) > 0 { // CMP-82: auto rules by description
		tools, autoRules = append(tools, rt...), aiRulesAutoPrompt(rules)
	}
	native := slot.p.SupportsTools()
	base := aiWithToolGuideFor(m.aiChatStablePrompt(root, rules), tools, false, fam) + autoRules + aiStepSystem(step.System)
	s.conv.Messages[userIdx].Note = m.aiChatTurnNote(memBlock) // the changing part rides on the message
	form := aiNativeFor(slot.cfg.Kind, native)
	history := m.aiChatTurnHistory(aiFamilySystem(fam, ai.SystemPrompt(base, tools, native)), native, slot.cfg.Kind) // earlier turns' tool results too
	sent := s.aiDeferTurnTools(tools, native, preload)                                                               // the prompt above names every tool: it stays the same as groups load
	mcpTools := m.aiMCPTurn(gen, ch)                                                                                 // MCP servers' tools, built on the goroutine
	// "@server:uri" words: MCP resources read on the goroutine (MCPX-12).
	mentions := m.aiMCPMentions(gen, ch, text, ai.SupportsImages(slot.p))
	// "@chat:", "@symbol:", "@diagnostics", "@diff", "@changes", "@url:"
	// words: read with the turn's own read-only tools (CMP-77).
	mentions = aiJoinMentions(mentions, aiContextMentions(text, root, tools))
	mcpLines := ""
	if mcpTools != nil {
		mcpLines = m.mcpPromptLines() // "GitHub is connected as … (read only)."
	}

	auto := s.autoApproveSet()
	hooks, out := aiActiveHooks(root), m.output // CMP-59: every hook event of this turn
	ctx, cancel := context.WithCancel(context.Background())
	s.chatCancel = cancel
	s.streaming = true
	s.act.begin(clock.Now())
	s.chatCh = ch
	send := func(msg tea.Msg) {
		select {
		case ch <- msg:
		case <-ctx.Done():
		}
	}
	agent := &ai.Agent{
		Provider:    slot.p,
		Tools:       m.aiRecallTurn(root, text).wrap(aiWithHookList(root, hooks, sent, out)), // OMX-12, OMX-18
		Native:      native,
		AutoApprove: auto,
		Policy:      s.aiApprovalPolicy(),       // CMP-61 (ai_autopilot.go)
		MaxSteps:    s.settings.MaxSteps,        // 0: ai.DefaultMaxSteps
		RepeatLimit: s.settings.RepeatCallLimit, // 0: ai.DefaultRepeatLimit
		BeforeCalls: aiBeforeCalls(root, call),
		Confirm:     aiChatConfirmFunc(gen, ch, auto, ""),
		Reasoning:   s.reasoningFor(slotName, slot.cfg, s.turnThink),
		Name:        aiSlotLabel(slotName, slot.cfg),
		Fallbacks:   s.aiFallbacks(slotName),                                   // OMX-4
		Compact:     aiWithCompactHooks(root, hooks, out, m.aiCompactor(slot)), // OMX-3, CMP-59
		PreTool:     aiPreToolHooks(root, hooks, out),                          // CMP-59
		// OMX-25: tool results are cut to what still fits the window.
		ContextWindow: aiContextWindow(s.settings, slot.cfg.Model),
	}
	agent.Inbox = m.aiBgTurnInbox(gen) // OMX-6: background runs hand their answers in
	ctx = context.WithValue(ctx, aiMailCtxKey{}, aiBgTurnKey(gen))
	s.turnThink = ""
	window := agent.ContextWindow
	crash.GoWith("the AI chat", func() {
		defer cancel()
		if mcpTools != nil {
			if extra := aiFilterTools(mcpTools(ctx), step.Tools); len(extra) > 0 {
				agent.Tools = append(agent.Tools, aiWithHookList(root, hooks, extra, out)...) // CMP-59: MCP matchers
				b := base
				if mcpLines != "" {
					b += "\nConnected services (MCP tools mcp__<server>__*):\n" + mcpLines
				}
				history[0].Content = ai.SystemPrompt(b, agent.Tools, native)
			}
		}
		emit := func(ev ai.Event) { send(aiChatEventMsg{gen: gen, ev: ev, ch: ch}) }
		if mentions != nil {
			aiAddMentioned(ctx, history, mentions, emit)
		}
		var ev ai.Event
		ctx := ai.WithSideUsage(ctx) // a summary before the turn counts in it
		if history, ev = aiCompactEarly(ctx, history, window, agent.Compact); ev.Kind == ai.EventCompacted {
			emit(ev)
		}
		turn := agent.Run(ctx, history, emit)
		stop := ""
		if ctx.Err() == nil { // a turn the user stopped is not asked to go on
			stop = aiRunStopHooks(root, hooks, out)
		}
		ch <- aiChatDoneMsg{gen: gen, stop: stop, turn: turn, user: userIdx, userText: text, form: form}
		close(ch)
	}, func() { // the chat turn ends instead of waiting for ever
		ch <- aiChatDoneMsg{gen: gen}
		close(ch)
	})
	return waitAIChat(ch)
}

// takeAttachments returns the attachments as the user message's context
// and image paths, and clears them.
func (s *aiState) takeAttachments() (string, []string) {
	var ctxParts, images []string
	for _, a := range s.attachments {
		if a.Image != "" {
			images = append(images, a.Image)
			ctxParts = append(ctxParts, "Attached image "+a.Label+" (sent as an image).")
			continue
		}
		ctxParts = append(ctxParts, "Attached "+a.Label+":\n```\n"+a.Text+"\n```")
	}
	s.attachments = nil
	return strings.Join(ctxParts, "\n\n"), images
}

// attachChips are the chips of the web attachments of the next message
// (MOB-5): the laptop's own attachments show as they always did.
func (s *aiState) attachChips() []ai.StoredAttach {
	var out []ai.StoredAttach
	for _, a := range s.attachments {
		if a.Kind != "" {
			out = append(out, ai.StoredAttach{Kind: a.Kind, Label: a.Label})
		}
	}
	return out
}

// aiChatBasePrompt is the chat's system prompt before the tool protocol.
// rules are the project rules read at the turn's start (added only when
// the user trusts them); memory is the turn's lessons block (OM-2), after
// the rules.
func (m *Model) aiChatBasePrompt(root string, rules ai.Rules, memory string) string {
	base := aiIdentityPrompt(root) + aiChatSystemPrompt + "\nWorkspace root: " + root + "\n" + ai.EnvBlock(aiEnvInfo()) + m.aiServicesPromptLine(root) + m.aiContainersPromptLine() + aiDBPromptLine(root) + m.aiWorkflowsPromptLine(root)
	if p := m.editor.Path(); p != "" {
		base += "\nThe open file is: " + p
	}
	return base + aiRulesPrompt(rules) + memory + aiSkillsPrompt(aiOfferedSkills(aiLoadSkills(root))) + ai.TodosPrompt(m.aiS().conv.Todos)
}

// aiChatStablePrompt is the system prompt of a plain chat turn before
// the tool protocol: aiChatBasePrompt without what changes between turns
// (the open file, the memory lessons, the todo list: aiChatTurnNote), so
// it is the same on every turn and the provider's prompt cache keeps it.
func (m *Model) aiChatStablePrompt(root string, rules ai.Rules) string {
	return aiIdentityPrompt(root) + aiChatSystemPrompt + "\nWorkspace root: " + root + "\n" + ai.EnvBlock(aiEnvInfo()) + m.aiServicesPromptLine(root) +
		m.aiContainersPromptLine() + aiDBPromptLine(root) + m.aiWorkflowsPromptLine(root) +
		aiRulesPrompt(rules) + aiSkillsPrompt(aiOfferedSkills(aiLoadSkills(root)))
}

// aiChatTurnNote is what changes between turns, for the turn's user
// message ("" when there is nothing): the open file, the memory lessons
// (OM-2) and the open todo list (OMX-7).
func (m *Model) aiChatTurnNote(memory string) string {
	note := ""
	if p := m.editor.Path(); p != "" {
		note += "\n\nThe open file is: " + p
	}
	note += memory + ai.TodosPrompt(m.aiS().conv.Todos)
	if note == "" {
		return ""
	}
	return aiTurnNoteHead + strings.TrimLeft(note, "\n")
}

// aiTurnNoteHead opens a turn note after the user's text.
const aiTurnNoteHead = "[termocode's context for this message, not written by the owner]\n"

// autoApproveSet is ai_auto_approve as a set (one per agent: "Always
// allow" adds to it while the agent runs).
func (s *aiState) autoApproveSet() map[string]bool {
	auto := map[string]bool{}
	for _, c := range s.settings.AutoApprove {
		if aiAutoApproveSaved(c) { // containers: session only (CP-9)
			auto[c] = true
		}
	}
	return auto
}

// aiChatConfirmFunc asks the user through the chat channel to allow a
// mutating tool call. auto is the agent's auto-approve set: "Always
// allow" adds the class for the rest of the agent's turn (it is only
// read on the agent's goroutine). step names the pipeline step that asks
// ("" in a plain turn).
func aiChatConfirmFunc(gen uint64, ch chan tea.Msg, auto map[string]bool, step string) ai.ConfirmFunc {
	return func(ctx context.Context, t ai.Tool, human string) bool {
		reply := make(chan bool, 1)
		select {
		case ch <- aiChatConfirmMsg{gen: gen, tool: t, human: human, reply: reply, ch: ch, step: step, note: aiApprovalNoteText(ai.ApprovalNoteFrom(ctx))}:
		case <-ctx.Done():
			return false
		}
		select {
		case ok := <-reply:
			// "Always allow" saved the class before replying.
			if ok && t.Class != "" {
				if p, err := ai.ConfigPath(); err == nil && contains(ai.LoadSettings(p).AutoApprove, t.Class) {
					auto[t.Class] = true
				}
			}
			return ok
		case <-ctx.Done():
			return false
		}
	}
}

// onAIChatEvent applies one streamed agent event to the transcript.
func (m *Model) onAIChatEvent(msg aiChatEventMsg) tea.Cmd {
	s := m.aiS()
	if msg.gen != s.chatGen {
		return waitAIChat(msg.ch) // stale: keep draining
	}
	s.streamSteps++
	s.act.onEvent(msg.ev, clock.Now())
	last := func() *ai.StoredMessage {
		if n := len(s.conv.Messages); n > 0 {
			return &s.conv.Messages[n-1]
		}
		return nil
	}
	switch msg.ev.Kind {
	case ai.EventText:
		if l := last(); l != nil && l.Role == ai.StoredAssistant {
			l.Text = s.streamText.add(l.Text, msg.ev.Text)
		} else {
			s.conv.Messages = append(s.conv.Messages, ai.StoredMessage{Role: ai.StoredAssistant, Text: msg.ev.Text})
		}
	case ai.EventToolStart:
		if l := last(); l != nil && l.Role == ai.StoredAssistant && strings.TrimSpace(l.Text) == "" {
			s.conv.Messages = s.conv.Messages[:len(s.conv.Messages)-1]
		}
		line := "⚙ " + msg.ev.Detail
		if msg.ev.Tool == "skill_load" { // OM-4: a small chip, not a tool line
			line = aiSkillChip + aiSkillArgName(msg.ev.Args)
		}
		s.conv.Messages = append(s.conv.Messages, ai.StoredMessage{Role: ai.StoredTool, Text: line})
		s.toolArgs = nil
		if aiMCPTool(msg.ev) { // MCPX-33: its details button
			s.toolArgs = msg.ev.Args
			if s.toolArgs == nil {
				s.toolArgs = map[string]any{}
			}
		}
		s.aiAuditStart(msg.ev)
	case ai.EventToolResult:
		m.aiAuditResult(msg.ev)
		if l := last(); l != nil && l.Role == ai.StoredTool {
			if !strings.HasPrefix(l.Text, aiSkillChip) || strings.HasPrefix(msg.ev.Detail, "error:") {
				l.Text += " → " + aiShortResult(msg.ev.Detail)
			}
			if s.toolArgs != nil && aiMCPTool(msg.ev) {
				s.aiKeepToolDetail(len(s.conv.Messages)-1, l.Text, s.toolArgs, msg.ev.Detail)
			}
			if msg.ev.View != nil { // MOB-10: the phone draws it under the line
				l.Block = msg.ev.View
			}
		}
		s.toolArgs = nil
		for _, n := range s.aiTakeToolNotes() { // MCPX-38: for the user, not the model
			s.conv.Messages = append(s.conv.Messages, ai.StoredMessage{Role: ai.StoredTool, Text: n})
		}
		for _, c := range s.aiTakeRecallChips() { // OMX-18
			s.conv.Messages = append(s.conv.Messages, ai.StoredMessage{Role: ai.StoredTool, Text: c})
		}
	case ai.EventToolNote:
		s.aiAddToolNote(msg.ev.Detail)
	case ai.EventFallback: // OMX-4: the turn moved to a backup model
		if l := last(); l != nil && l.Role == ai.StoredAssistant && strings.TrimSpace(l.Text) == "" {
			s.conv.Messages = s.conv.Messages[:len(s.conv.Messages)-1]
		}
		s.conv.Messages = append(s.conv.Messages, ai.StoredMessage{Role: ai.StoredTool, Text: aiFallbackMark + ai.Redact(msg.ev.Detail)},
			ai.StoredMessage{Role: ai.StoredAssistant, Model: msg.ev.Label}) // the answer is labelled with the backup's model
	case ai.EventError:
		s.conv.Messages = append(s.conv.Messages, ai.StoredMessage{Role: ai.StoredError, Text: ai.Redact(msg.ev.Detail)})
		recordError("[ai] chat: " + ai.Redact(msg.ev.Detail))
		m.aiAuditUsage(msg.ev)
		s.aiKeepGoingUsage(msg.ev.Usage)
	case ai.EventDone:
		m.aiAuditUsage(msg.ev)
		s.aiKeepGoingUsage(msg.ev.Usage)
		s.keep.stepLimit, s.keep.stuck = msg.ev.StepLimit, msg.ev.RepeatStop
	case ai.EventCompacted: // OMX-3
		s.aiMarkCompacted(msg.ev.Detail)
	}
	return waitAIChat(msg.ch)
}

// aiTextAppender appends streamed tokens to a message text without
// copying the whole text for each token: it keeps one growing buffer
// whose String() is the text. When the text was changed elsewhere (it is
// no longer the buffer's string) it starts over from that text.
type aiTextAppender struct{ buf []byte }

// add returns cur+delta. The bytes of a returned string are never
// written again (only bytes after its end are), so it stays valid.
func (a *aiTextAppender) add(cur, delta string) string {
	if len(a.buf) != len(cur) || unsafe.StringData(cur) != unsafe.SliceData(a.buf) {
		a.buf = make([]byte, len(cur), len(cur)+len(delta)+256)
		copy(a.buf, cur)
	}
	a.buf = append(a.buf, delta...)
	return unsafe.String(unsafe.SliceData(a.buf), len(a.buf))
}

// aiShortResult is a one-line summary of a tool result.
func aiShortResult(s string) string {
	s = strings.TrimSpace(s)
	n := strings.Count(s, "\n") + 1
	first := strings.SplitN(s, "\n", 2)[0]
	if r := []rune(first); len(r) > 48 {
		first = string(r[:48]) + "…"
	}
	if n > 1 {
		return fmt.Sprintf("%s (%d lines)", first, n)
	}
	return first
}

// onAIChatConfirm opens the confirm gate for a mutating tool.
func (m *Model) onAIChatConfirm(msg aiChatConfirmMsg) tea.Cmd {
	s := m.aiS()
	if msg.gen != s.chatGen {
		msg.reply <- false
		return waitAIChat(msg.ch)
	}
	s.confirm = &aiPendingConfirm{tool: msg.tool, human: msg.human, reply: msg.reply}
	buttons := aiToolCardButtons(msg.tool)
	who := "AI"
	if msg.step != "" {
		who = aiOneLine(aiCleanText(msg.step)) // which step of the run asks
	}
	body := msg.human
	if msg.note != "" { // CMP-61: why the policy asks
		body += "\n\n" + msg.note
	}
	m.confirm = confirm.New("✦ "+who+" wants to: "+msg.tool.Label(), body, buttons)
	if strings.HasPrefix(msg.tool.Name, "db_") {
		m.confirm = m.confirm.WithScrollText() // the whole SQL, Up/Down scroll
	}
	if msg.tool.Name == "profile_draft" || msg.tool.Name == "model_slot_draft" || msg.tool.Name == "agent_run_start" || msg.tool.Name == "mcp_server_add" || strings.HasPrefix(msg.tool.Name, "workflow_") {
		m.confirm = m.confirm.WithScrollText().WithWideText() // AH-8: the whole draft, indents kept, Up/Down scroll
	}
	m.confirm.SetSize(m.w, m.h)
	m.confirmOpen = true
	m.confirmKind = confirmKindAITool
	return tea.Batch(waitAIChat(msg.ch), m.notifyOS("AI needs your input"))
}

// aiToolCardButtons are the buttons of an agent tool's card. Deny is the
// safe answer: it is never red, it comes first and it has the focus, so
// Enter alone never lets the AI act (AH-1). A database write is styled as
// the danger.
func aiToolCardButtons(t ai.Tool) []confirm.Button {
	allow := confirm.Button{ID: "allow", Title: "Allow", Style: confirm.StylePrimary}
	if title, ok := aiItermocWriteAllow[t.Name]; ok { // AH-8: the button names the action
		allow.Title = title
	}
	if title, ok := aiAgentRunAllow[t.Name]; ok { // G-API
		allow.Title = title
	}
	if t.Name == "mcp_server_add" { // MCPX-37
		allow.Title = "Add server"
	}
	deny := confirm.Button{ID: "deny", Title: "Deny"}
	if title, ok := aiWorkflowAllow[t.Name]; ok { // WFX-9
		allow.Title = title
	}
	if title, ok := aiChatSchedAllow[t.Name]; ok { // CMP-43: Cancel first
		allow.Title, deny.Title = title, "Cancel"
	}
	if aiWorkflowCancelFirst[t.Name] || aiStashLosesData(t) {
		deny.Title = "Cancel"
	}
	if aiGitAsksEveryTime(t) { // the GUI asks every time (ai_git_cards.go)
		deny.Title, allow.Style = "Cancel", confirm.StyleDestructive
	}
	var more []confirm.Button
	if t.Class != "" {
		more = append(more, confirm.Button{ID: "always", Title: "Always allow " + t.Class})
	}
	more = append(more, aiServicesConfirmButton(t.Class)...) // "Always in this project"
	if strings.HasPrefix(t.Name, "db_") {
		allow.Style = confirm.StyleDestructive // the card only opens for a write or an analyze
	}
	return append([]confirm.Button{deny, allow}, more...)
}

// answerAIToolConfirm replies to the waiting agent.
func (m *Model) answerAIToolConfirm(id string) tea.Cmd {
	s := m.aiS()
	p := s.confirm
	s.confirm = nil
	if p == nil {
		return nil
	}
	ok := id == "allow" || id == "always" || id == "project"
	if id == "project" { // services: "Always in this project" (ai_services_tools.go)
		m.aiServicesAllowProject()
	}
	if id == "always" && p.tool.Class == ai.ClassContainers {
		// "Always allow containers": this session only, never config.json
		// (a host action can touch another project's containers).
		m.aiContainersAllowSession()
	} else if id == "always" && p.tool.Class != "" {
		if path, err := ai.ConfigPath(); err == nil {
			cur := ai.LoadSettings(path)
			if !contains(cur.AutoApprove, p.tool.Class) {
				cur.AutoApprove = append(cur.AutoApprove, p.tool.Class)
				_ = ai.SaveSettings(path, cur)
			}
			s.settings.AutoApprove = cur.AutoApprove
		}
	}
	p.reply <- ok
	return nil
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// onAIChatDone finalises a turn: saves the chat and refreshes anything
// the tools may have changed on disk.
func (m *Model) onAIChatDone(msg aiChatDoneMsg) tea.Cmd {
	s := m.aiS()
	if msg.gen != s.chatGen {
		return nil
	}
	if msg.run != nil {
		m.finishAIRun(*msg.run)
	} else if msg.turn != nil {
		aiKeepTurn(s.conv.Messages, msg.user, msg.userText, msg.turn, msg.form, s.settings.ToolTurnsKept())
	}
	s.streaming = false
	s.chatCancel = nil
	s.bgMail.closeKey(aiBgTurnKey(msg.gen))
	m.aiBgFlush() // OMX-6: background runs this turn started join the chat
	if n := len(s.conv.Messages); n > 0 && s.conv.Messages[n-1].Role == ai.StoredAssistant && s.conv.Messages[n-1].Run == nil && strings.TrimSpace(s.conv.Messages[n-1].Text) == "" {
		s.conv.Messages = s.conv.Messages[:n-1]
	}
	if err := s.store.Save(&s.conv); err != nil {
		recordError("[ai] save chat: " + err.Error())
	}
	m.aiRestoreTurnDone()
	m.persistAIState()
	_, cmd := m.aiSyncIDE("", aiSyncDisk)                        // each tool synced already; this catches the rest
	mem := tea.Batch(m.aiMemoryAfterTurn(), m.aiWakeAfterTurn()) // OM-2: lessons, beside the chat; a voice reply read aloud
	queued := m.aiStartQueuedRun()                               // G-API: a run the AI started waits for this turn
	if rc, ok := m.updateRestartAfterAI(); ok {
		return tea.Batch(cmd, rc) // SCN-32: Restart waited for this turn
	}
	var more tea.Cmd
	if more = m.aiSendQueued(); more != nil { // CMP-46: what the phone lined up goes next
		return tea.Batch(cmd, mem, queued, more)
	}
	if msg.run == nil {
		if more = m.aiOnStopHook(msg.stop); more == nil { // CMP-59: a stop hook first
			more = m.aiKeepGoingNext() // OMX-7: open todos, keep going on
		}
	}
	var notice tea.Cmd
	if !s.streaming { // a stop hook or keep going sent the next turn: the run goes on
		notice = m.notifyOS("AI run ended")
	}
	return tea.Batch(cmd, mem, notice, queued, more, m.aiShipOnChatDone()) // OMX-15: ship mode
}

// persistAIState stores the open chat id + scroll in session.json.
func (m *Model) persistAIState() {
	s := m.aiS()
	sess := loadSession()
	if len(s.conv.Messages) > 0 {
		sess.AILastChat = s.conv.ID
		s.holdChat(s.conv.ID) // other windows now leave it alone
	} else {
		sess.AILastChat = ""
		s.claim.Release()
		s.claim = nil
	}
	sess.AIChatScroll = s.scroll
	saveSession(sess)
}

// restoreAIChat loads the last chat + scroll position from session.json.
func (s *aiState) restoreAIChat() {
	if s.restored {
		return
	}
	s.restored = true
	sess := loadSession()
	s.profile = sess.AIProfile // the workspace's agent profile (U20 AP-5)
	if sess.AILastChat == "" || !s.holdChat(sess.AILastChat) {
		return // none, or another window shows it: start a new chat
	}
	if c, err := s.store.Load(sess.AILastChat); err == nil {
		aiMarkInterrupted(&c)
		s.conv = c
		s.scroll = sess.AIChatScroll
	}
}

// openAIPanel shows (and optionally focuses) the chat panel.
func (m *Model) openAIPanel(focus bool) tea.Cmd {
	s := m.aiS()
	s.restoreAIChat()
	if mcp.LoadSettings(mcpConfigPath()).Enabled {
		m.aiMCP() // reads mcp.json (starts nothing): the header chip knows the services
	}
	if !m.actionsPanelVisible() {
		m.actionsOpen = true
		m.actionsPinned = true
		m.persistActionsState()
		m.applyLayout()
		if !m.actionsPanelVisible() && m.showExp {
			// A small window (60x20): the explorer leaves no room for the
			// chat, so the explorer steps aside instead of the chat
			// silently not showing.
			m.showExp = false
			m.applyLayout()
		}
	}
	if focus {
		s.focused = true
	}
	return nil
}

// toggleAIPanel is the status-badge click.
func (m *Model) toggleAIPanel() tea.Cmd {
	if m.actionsPanelVisible() {
		m.closeActionsPanel()
		m.aiS().focused = false
		m.applyLayout()
		return nil
	}
	return m.openAIPanel(true)
}

// newAIChat starts an empty conversation (the old one stays in history).
func (m *Model) newAIChat() tea.Cmd {
	m.startNewAIChat()
	return m.openAIPanel(true)
}

// startNewAIChat stops the running turn and opens an empty conversation,
// without touching the panel (the web's chat.new keeps the laptop's
// focus where it is).
func (m *Model) startNewAIChat() {
	s := m.aiS()
	if s.chatCancel != nil {
		s.chatCancel()
		m.cancelAIReviewTurn()
	}
	s.chatGen++
	s.streaming = false
	s.run = nil
	s.conv = ai.NewConversation()
	s.attachments = nil
	s.scroll = 0
	s.restored = true
	m.persistAIState()
}

// openAIHistory lists stored chats.
func (m *Model) openAIHistory() tea.Cmd {
	s := m.aiS()
	list := s.store.List()
	if len(list) == 0 {
		return m.aiInfo("No saved AI chats yet")
	}
	items := make([]picker.Item, 0, len(list))
	for _, c := range list {
		hint := aiAge(c.UpdatedAtMs)
		if c.Schedule != nil { // CMP-43
			hint += " · ⏰ " + c.Schedule.Label()
		}
		items = append(items, picker.Item{ID: c.ID, Title: c.Title, Hint: hint})
	}
	m.picker = picker.NewItems(" AI Chat History ", items)
	m.picker.SetSize(m.w, m.h)
	m.pickerOpen = true
	m.pickerKind = pickerKindAIHistory
	return nil
}

func aiAge(ms int64) string {
	d := clock.Since(time.UnixMilli(ms))
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

// onAIHistoryPicked loads a stored chat.
func (m *Model) onAIHistoryPicked(id string) tea.Cmd {
	s := m.aiS()
	c, err := s.store.Load(id)
	if err != nil {
		return m.aiToastErr("Could not open chat", err)
	}
	if !s.holdChat(id) {
		return m.aiInfo("This chat is open in another termocode window")
	}
	m.aiShowStoredChat(c)
	return m.openAIPanel(true)
}

// aiShowStoredChat makes the loaded (and held) chat c the open one; any
// turn in the old one stops. The panel and focus are left as they are.
func (m *Model) aiShowStoredChat(c ai.Conversation) {
	s := m.aiS()
	if s.chatCancel != nil {
		s.chatCancel()
		m.cancelAIReviewTurn()
	}
	s.chatGen++
	s.streaming = false
	s.run = nil
	aiMarkInterrupted(&c)
	s.conv = c
	s.scroll = 0
	s.restored = true
	m.persistAIState()
}

// aiInfo pushes an info toast.
func (m *Model) aiInfo(text string) tea.Cmd {
	var c tea.Cmd
	m.toast, c = m.toast.Push(toast.Info, text)
	return c
}

// aiAttachCurrent attaches the selection (or the whole file) to the next
// chat message and opens the panel.
func (m *Model) aiAttachCurrent() tea.Cmd {
	if c, ok := m.aiReady(); !ok {
		return c
	}
	t, ok := m.aiCaptureTarget(false)
	if !ok {
		return m.aiInfo("Open a file first")
	}
	s := m.aiS()
	label := filepath.Base(t.path)
	var text string
	if t.hadSelection {
		label += fmt.Sprintf(":%d-%d", t.start+1, t.end)
		text = strings.Join(t.full[t.start:t.end], "\n")
	} else {
		text = strings.Join(t.full, "\n")
	}
	if len(text) > aiMaxAttach {
		text = text[:aiMaxAttach] + "\n… [truncated]"
	}
	s.attachments = append(s.attachments, aiAttachment{Label: label, Text: text})
	m.openAIPanel(true)
	return m.aiInfo("Attached " + label + " to the AI chat")
}

// aiApplyLastCodeBlock proposes the newest code block as the whole file.
func (m *Model) aiApplyLastCodeBlock() tea.Cmd {
	s := m.aiS()
	for i := len(s.conv.Messages) - 1; i >= 0; i-- {
		if s.conv.Messages[i].Role != ai.StoredAssistant {
			continue
		}
		if code, ok := ai.FirstCodeBlock(s.conv.Messages[i].Text); ok {
			return m.proposeWholeFile(code, "chat code block")
		}
	}
	return m.aiInfo("No code block in this chat")
}
