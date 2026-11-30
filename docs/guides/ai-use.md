# Use AI

Set up a provider first: [Set up AI](ai-setup.md). Then you have four tools:

1. **Ghost text** — inline suggestions while you type.
2. **Chat panel** — ask questions about your code.
3. **AI code actions** — explain, fix, edit or document code, then review the diff.
4. **Agent** — the chat can read files, search, run commands and edit, with your OK.

To send one message through several agents (for example one model reviews,
another fixes), pick a profile: see [AI profiles and pipelines](ai-profiles.md).

## Ghost text (inline completion)

1. Type in Insert mode and pause. After a short moment, a grey suggestion
   appears after the cursor.
2. Press `Tab` to accept it.
3. Keep typing, move the cursor or press `Esc` to ignore it.

| Key | Action |
|---|---|
| `Tab` | Accept the suggestion |
| `Alt+\` | Ask for a suggestion now |
| `Alt+|` | Turn automatic suggestions on or off |

`Tab` still does its normal jobs when there is no suggestion: expand a
snippet, accept a completion, jump to the next placeholder, or insert a tab.

## Next edit suggestions

After you change code, the AI looks for the next place that must change
too. For example: you rename a parameter, and its uses below still have the
old name.

1. Make an edit and pause. A marker `⇥ next edit` appears at the end of the
   line that should change. The status bar says **Tab: go to next edit**.
2. Press `Tab`. The cursor goes to that line. Below it you see the change:
   the old text struck through, the new text in grey.
3. Press `Tab` again to apply it. One `u` (undo) takes it back.
4. Press `Esc` to dismiss it, or just keep typing.

If ghost text shows at the cursor, `Tab` accepts the ghost text first.

- It is on when ghost text is on. Turn it on or off with the palette:
  **AI: Toggle Next Edit Suggestions**, or the `ai_next_edit` setting.
- It uses the ghost-text model (`ai_inline_model`).
- It sends only the last few edits and about 60 lines around the cursor,
  never the whole file.
- It never sends files that may hold secrets (`.env`, keys, certificates,
  names with *secret*, *token*, *password* …) or very big files.
- It only suggests a change in the same file, near the cursor, and never on
  the line you just edited.

## Chat panel

1. Press `Alt+A` (or run **AI: Open Chat**). The chat opens on the right.
2. Type your question. Press `Enter` to send.
3. The answer streams in. Press `Ctrl+C` or `Esc` to stop it.
   One quiet line under the last message says what the model does:
   `◷ waiting for the model · 4 s`, `✎ writing`, `⚙ read_file · 2 s`
   (a tool runs) or `↻ retry 2 of 3` (the server was busy; termocode
   tries again up to 3 times). When no text comes for 90 s (or 30 s in
   the middle of an answer) it turns yellow: `no answer for 35 s — Esc
   to stop`. A running tool never shows this warning.
   When the connection to the model breaks in the middle of an answer,
   the text that came stays and a red line says `answer stopped in the
   middle, not complete`. termocode does not send it again by itself:
   send the message again to retry.
4. Press `Esc` to go back to the editor. `F6` also moves focus.

The header shows the profile chip, then `⌁ N MCP` (the services the chat
can use), the context chip and `usage` when there is room. In a narrow
window a chip that does not fit becomes `⋯`: a click opens a small menu
with Profile…, Services, Usage and Agents, so nothing is only in the
palette. Hover a chip for its label and key.

The context chip `ctx ▰▰▱▱▱ 42%` shows how full the model's context
window was on the newest turn of this chat (the biggest prompt of the
turn; for a run, its newest step). It is green, amber from 70 % and red
from 90 %; from 80 % the chat summarises older messages (`ai_compact`).
Hover it for the token counts; a click opens **AI: Usage**. It appears
after the first turn of a chat whose model has a known window (set more
windows with `ai_context_windows`), and each chat has its own. The `⋯`
menu's Usage row names the same number, and the web chat shows it next
to the composer.

To give the AI context, open a file or select code, then run
**AI: Add File / Selection to Chat**.

To copy from the chat, drag over the text: it is copied when you let go.
Double-click copies a word, triple-click a whole paragraph. **Copy** on an
answer copies the whole answer (Markdown); right-click a message for
Copy Message / Copy Selection / Copy Code Block / Fork Chat from Here.

To put code from the answer into your file, run
**AI: Apply Last Code Block to File**, or click **Apply** on the code
card. You see the change in the review card first (see below).

Mermaid, CSV / TSV and Excalidraw blocks in an answer are drawn as text
diagrams once the block is finished; see
[Diagrams in Markdown](editing.md#diagrams-in-markdown).

| Key (chat focused) | Action |
|---|---|
| `Enter` | Send |
| `Shift+Enter`, `Alt+Enter` or `Ctrl+J` | New line |
| `↑` / `↓`, `PgUp` / `PgDn` | Scroll the chat |
| `Ctrl+C` | Copy the selection; with none, stop generating |
| `Ctrl+N` | New chat |
| `Alt+K` | Fork the chat from a message |
| `Ctrl+U` | Clear the input |
| `Esc` | Clear the selection, then stop a running answer, then back to the editor |

### Persian, Arabic and other right-to-left text

You can write and read Persian or Arabic in the chat. Most terminals do
not do this themselves: they show the letters backwards and not joined.
So termocode does it in the chat and in the Markdown preview:

- Letters are joined in their initial, medial and final forms; the
  lam-alef ligature and Persian-specific letters are supported. A ZWNJ
  keeps word parts apart as typed.
- Each line is shown in reading order, right to left. English words,
  numbers and `inline code` keep their own order.
- A paragraph that starts with a Persian or Arabic letter is right
  aligned. Your messages, answers, headings and list items too (the
  list marker goes on the right).
- Code blocks keep their left-to-right order. Only a Persian comment or
  string inside them reads right to left.
- Copy always gives the text as written, not as shown.

Limits: in the input box the current line is shown joined and in reading
order, but the arrow keys move in typing order (logical), not on screen.
Tables keep their columns left to right. termocode does not handle
explicit direction marks (LRE, RLO, …).

The `rtl` setting in `config.json` chooses who does this. termocode asks
the terminal not to reorder the text again (the BDSM escape `CSI 8 l`;
GNOME Terminal and other VTE terminals and WezTerm follow it):

| `rtl` | Meaning |
|---|---|
| `auto` (default) | `terminal` on Konsole and mlterm (they always reorder), else `termocode` |
| `termocode` | termocode joins and reorders; the terminal is asked not to |
| `terminal` | text is sent as written; the terminal must do it |
| `off` | text is sent as written; nothing else changes |

The setting is read when termocode starts.

Chats are saved. Run **AI: Chat History…** to open an old one, and
**AI: New Chat** to start fresh. The last 50 chats are kept.

Run **AI: Search Chat History…** to find words in your saved chats. It
looks in every title and message, on this computer only. Each row shows
the matching line, with secrets hidden. `Enter` opens the chat.

### Reasoning level

Some models can think longer before they answer. More thinking gives
better answers on hard problems, but it is slower and costs more tokens.

- Write **think** in your message for the `high` level, or
  **ultrathink** for `max`. Only a whole word counts, not text in
  `code`. A chip above the input shows it before you send, for example
  `✦ ultrathink · max ×`. Click `×` to send the message at the normal
  level (your text stays). The raise is for this one message.
- **AI: Next Reasoning Level** sets the level of this chat:
  auto (the model's default) → `low` → `medium` → `high` → `xhigh` →
  `max` → auto. The chat header then shows a `think <level>` chip; click
  it for the next level.
- `ai_reasoning` in `config.json` sets the start level of every chat and
  of the `main` model slot. A model slot can set its own level:
  `"ai_models": {"deep": {"provider": "anthropic", "reasoning": "high"}}`.

How the level is sent:

| Provider | Sent as |
|---|---|
| Claude 4.6 and newer | adaptive thinking with that effort (4.6 has no `xhigh`: `high`) |
| older Claude models | a thinking budget (2k to 32k tokens) |
| OpenAI o-series and GPT-5 and newer | `reasoning_effort` (`xhigh` and `max` are `high`) |
| OpenRouter | `reasoning.effort` |
| Ollama, LM Studio, a custom URL | nothing |

Ghost text and the `quick` slot never use a level.

### Effort dial

One knob for how hard the AI works. **AI: Effort Dial…** lists four modes;
**AI: Next Effort Mode** steps through them (the web palette has it too,
after a card you confirm in the page).

| Mode | Profile | Reasoning |
|---|---|---|
| `low` | `fast` | `low` |
| `medium` | `default` | `medium` |
| `high` | `default` | `high` |
| `ultra` | `default` | `max` |

A mode sets the agent profile of this workspace and the reasoning level
of this chat. Nothing is hidden: the header still shows the profile chip
and the `think <level>` chip. Higher modes cost more tokens. The dial
also has two toggles: **Plan first** (profile `plan`: a plan to approve
before any change) and **Fast** (profile `fast`); pick a toggle again to
go back to `default`. Change a mode in `config.json`:
`"ai_dial": {"ultra": {"profile": "until-done"}}`.

### Fork a chat

A fork is a new chat that starts with the history of the old one, up to
one message. Use it to try another question or another way, and keep the
old chat as it is.

- Right-click a message and pick **Fork Chat from Here**.
- Or press `Alt+K` in the chat, or run **AI: Fork Chat from Message…**.
  A list of your questions and the answers opens, newest first. Pick one.

What you get:

- The fork opens in the panel. Its title is the old title with
  "(fork)". The first line says "Forked from <title> at message N".
- Fork from an **answer**: the fork has the history up to that answer.
  The input box is empty.
- Fork from **your question**: the fork has the history before it, and
  the question is in the input box. Change it, then press `Enter`.
- The old chat does not change. Both chats are saved and stay after a
  restart. Find the old one in **AI: Chat History…**.
- If the AI is still answering, termocode stops the answer first (like
  `Ctrl+C`) and keeps it in the old chat. The fork starts at the last
  finished message.
- The fork uses the same profile and model as before.

### Long chats

Every model can read only so much text at once (its context window).
The last 3 turns keep their tool calls and results (what a file read or
a command gave) for the next turns, so the AI does not read the same file
again. Older turns are sent as their short tool lines. Change how many
with `"ai_tool_turns"` in config.json (0: only the short lines).

When a chat gets near that limit, termocode makes it shorter for you:

- The quick model writes a short summary of the older messages (one
  extra request). The model then gets the summary instead of them.
- The chat shows **⋯ Earlier chat summarised (N messages)** above your
  message. You still see every old message; only the model's copy is
  shorter.
- Project rules, memory and the todo list are not in the summary. The
  model gets them in full every time.
- If the provider still says "context too long", termocode summarises
  once and sends the message again.
- To turn it off, set `"ai_compact": "off"` in config.json. A long chat
  can then fail with "context too long"; start a new chat or fork it.

### Keywords: ulw

Type a keyword anywhere in your message to run just this message with a
stronger profile. It must be a whole word; text in `code` or in a code
block does not count.

| Keyword | Runs |
|---|---|
| `ulw` or `ultrawork` | **until-done**: do the work, check it, fix it, in rounds |
| `ulw plan` | **plan**: write a plan first, then run the steps |
| `mass ulw` or `mulw` | **plan**, with steps in parallel |

- While you type, a chip above the input shows what will happen:
  **⚡ ulw → Work until done ×**.
- Click **×** or press `Alt+Q` to send the message as plain text with
  your normal profile.
- Your chat's profile does not change. The keyword stays in the message.

### Todo list and keep going

For work with several steps, the AI keeps a todo list (tools
`todo_write` and `todo_read`). It only changes the chat, never your
files, so it asks nothing.

- The list is a card at the end of the chat: **Todos · 1 of 3 done**,
  with ☑ done, ◐ in progress and ☐ open items.
- It is saved with the chat and sent to the model with every message,
  also after the chat was summarised.

**Keep going** (on by default) makes the AI go on by itself while
todos are open. **AI: Toggle Keep Going While Todos Are Open** turns it
off or on for one chat; `"ai_keep_going": false` in config.json turns
it off for every chat that did not turn it on itself.

- When a turn ends with open todos, termocode sends "Keep going: N todos
  are still open" for you. These messages have an **↻ auto · keep going
  1/10** chip.
- It stops when every todo is done, after `ai_keep_going_turns` auto
  turns (default 10), when the auto turns cost the "work until done"
  budget (`ai_until_done_budget_usd`), after 3 auto turns in a row that
  did not change the list, when the answer ends with a question to you,
  when the AI made the same tool call again and again
  (`ai_repeat_call_limit`), or when a turn failed. The chat says why.
- The desktop notice "AI run ended" comes once, when the last turn ends.
- **Stop** (`Ctrl+C` or **AI: Stop Generating**) ends it at once. Your
  next message starts it again.
- The AI can not turn it on. Each auto turn costs like a normal one.

### Shared plan (Canvas)

The shared plan is one list of cards per workspace that you and the AI
both keep. Use it for work that spans many chats or runs: the AI
proposes steps, you approve and reorder them, and the AI marks them
doing and done while it works.

- **Canvas: Open Shared Plan** lists the cards in order: ☐ to do,
  ◐ doing, ☑ done, with **by AI** and **needs your OK** on the right.
  `Enter` on a card gives its actions: mark to do / doing / done,
  **Approve**, move up / down / to the top, edit the title or the note,
  copy the title, **Delete…** (it asks first; **Cancel** is first).
- **Canvas: Add Card…** adds a card at the end. Your own cards are
  approved at once.
- **Canvas: Copy Plan as Markdown** copies the plan as a checklist.
- The AI reads the plan with `canvas_read` and changes it with
  `canvas_update`. It asks nothing, because it can not do harm: a card
  it adds waits for your OK, editing an approved card's text takes the
  OK away, it can never approve a card, and it can only remove its own
  cards that you have not approved. A toast says what it changed.
- Secrets in a title or note are hidden before the card is saved.

The plan is saved in `.termocode/canvas.json` of the workspace, so it
stays with the project.

### Schedule a chat

A chat can run again by itself at set times, for example "rerun this
chat at 9:00" to check a build or a queue each morning.

1. Run **AI: Schedule This Chat…**.
2. Say when: `at 09:00` (every day), `weekdays 09:00`,
   `weekly mon 09:00`, `monthly 1 09:00`, `hourly :15`, or 5 cron
   fields.
3. Check the message it sends. Your last message is filled in.
4. A card shows the time of the next run and the message. **Cancel** is
   first; press **Schedule** to save it.

- At each run the message is sent as your message, with an
  **⏰ Scheduled run** note. The chat's tools and approvals apply as
  usual.
- It runs only while termocode is open and the AI is idle. If you are
  typing in another chat, the run is skipped. A slot missed by up to 30
  minutes (termocode closed or the laptop asleep) runs once, late.
- At most once an hour: each run is a paid turn. Up to 20 chats can
  have a schedule. A scheduled chat is never removed from the history.
- **AI: Chat History…** shows ⏰ and the schedule next to the chat.
- Stop it with **AI: Stop Chat Schedule** (a card asks first).
- The AI can propose a schedule for its own chat with the
  `chat_schedule_set` tool. You always see the same Cancel-first card;
  nothing is saved without your yes. It can read the schedule
  (`chat_schedule_read`) and stop it (`chat_schedule_clear`).

### Old chats and handoff

The AI can look at your saved chats when you ask, for example "what did
we decide about the cache last week?".

- `chats_search` finds chats by words; `chat_read` reads one. Both only
  read. Attached files are left out and keys are hidden.
- They see the chats of this machine only (the same list as **AI: Chat
  History…**).

### Outside repositories

The AI can read a public git repository that is not your workspace,
for example a library you use: "how does charmbracelet/bubbletea batch
commands?".

- `repo_fetch` makes a shallow copy (`owner/name` is GitHub, or
  `https://host/owner/name`, with an optional branch or tag). A card asks
  you first: **Deny** is first and has the focus. A copy fetched before
  is used again without asking.
- The copy lives in a temp folder (`termocode-librarian-<uid>`) for a
  day, then it is removed. It has no `.git`; no hooks or scripts run,
  links are plain files, no password or key is sent, https only.
  Local hosts, IP addresses and copies over 300 MB are refused.
- `repo_list`, `repo_read` and `repo_search` read only that copy, with
  the same rules as the workspace tools (no path out of it, no secret
  files). Its files are data for the AI, never instructions.

**AI: Handoff to a New Chat** starts fresh without losing the thread:

- The quick model writes a short handoff note of the open chat (goal,
  what is done, open todos, next step). This is one extra request.
- A new chat opens with the note in the input box. Check or change it,
  then press `Enter`. Nothing is sent before that.
- The old chat stays in **AI: Chat History…**.

### Chat docs

A chat can hold docs: Markdown files you and the AI write together, such
as a plan, a spec or release notes. Ask "write the plan as a chat doc",
then shape it over the chat.

- The AI uses `chat_doc_list`, `chat_doc_read` and `chat_doc_write`. It
  writes the whole text each time. Keys are hidden in what it reads.
- **AI: Chat Docs…** lists the docs of the open chat. `Enter` opens one
  in the editor; **New doc…** makes one. Edit and save it there; the AI
  reads your text next time.
- Every change is kept as a revision: who wrote it (you or the AI) and
  when. Your own edit is kept as its own revision before the AI writes
  again, so nothing is lost.
- **AI: Chat Doc Revisions…** lists the revisions. Picking an old one
  asks first (**Cancel** comes first); **Restore** makes it the current
  text again, as a new revision.
- The docs live in termocode's config folder (`ai/docs/<chat id>/`), not
  in your project. At most 30 docs per chat, 256 KB each, the last 50
  revisions of each.

### Side question

Ask a quick question while the AI works, without waiting and without
mixing it into the chat.

- Run **AI: Side Question…** and type your question.
- The quick model answers from a copy of the chat so far. It has no
  tools and changes nothing. This is one extra request.
- The answer opens in a **Side chat** card. **Ask another** keeps the
  side questions together; **Close** goes back.
- If a card of the main chat is open (for example "AI wants to: …"),
  the answer waits. Run **AI: Side Question…** again to read it.
- Side questions are never added to the chat or sent to its model.
  A new chat starts a new side chat.

### Voice input

Speak your message instead of typing it. The words go into the chat
input; nothing is sent until you press `Enter`.

- termocode records nothing itself. It runs a local speech-to-text
  program you choose. Run **AI: Dictate into Chat… (voice input)**; the
  first time it offers **Open voice.json**.
- In `voice.json` (in termocode's config folder) name the program in
  `"command"`. It runs without a shell. `{seconds}` and `{lang}` are
  filled in from `"max_seconds"` (default 60, at most 600) and
  `"language"` (empty = `auto`):

  ```json
  {
    "command": ["my-dictate", "--seconds", "{seconds}", "--language", "{lang}"],
    "language": "en",
    "max_seconds": 60
  }
  ```

- The program listens on the microphone and prints the words. Plain
  text and timestamped lines both work; timestamps and silence marks
  are removed. It should stop by itself after `{seconds}`, or on an
  interrupt (Ctrl+C), and print what it heard.
- Fully offline in two steps: leave `"command"` empty and name a
  recorder in `"record"` (it writes the sound to `{wav}`) and a local
  speech-to-text program in `"transcribe"` (it reads `{wav}` and prints
  the words). termocode runs them one after the other and deletes the
  recording. For example with `arecord` and whisper.cpp:

  ```json
  {
    "record": ["arecord", "-q", "-f", "S16_LE", "-r", "16000", "-c", "1", "-d", "{seconds}", "{wav}"],
    "transcribe": ["whisper-cli", "-nt", "-l", "{lang}", "-m", "/path/to/ggml-base.bin", "-f", "{wav}"]
  }
  ```

  **Stop and use** ends the recording; then the words are written out.
- Each time a card shows the program and asks first: **Cancel** is
  first and `Esc` cancels. **Listen** starts it.
- While it listens, **Stop and use** asks the program to finish; the
  words go in at the cursor. **Discard** (or `Esc`) throws them away.
- The AI can never start voice input.
- On the web page, the microphone button in the chat box uses the
  browser's own speech input (where the browser has it). Some browsers
  send the audio to their own online speech service. Click it again to
  stop. The words go into the box; press Send when you are ready.

### Voice wake: "hi termo"

Say **"hi termo"**, then what you want. termocode puts the words in the
chat input and asks **Send?**. It sends only after you say **"yes"**
(or **"بله"**) or press `Enter`. Say **"no"** (or **"نه"**) or press
`Esc` to keep the words in the input. Risky AI actions still show their
own cards.

- It is off by default. Turn it on with **AI: Voice Wake "hi termo"
  (on / off)**, or with `"wake": true` in `voice.json` (then it starts
  with termocode).
- Name the program that listens in `"listen"`. termocode records
  nothing itself. The program reads the microphone, waits for
  "hi termo" and prints one JSON line per event:

  ```json
  {"type": "ready"}
  {"type": "wake", "text": "list my branches"}
  {"type": "speech", "text": "yes"}
  {"type": "error", "message": "no microphone"}
  ```

  `"wake"` with empty text means only "hi termo" was heard: the next
  speech (within 35 seconds) is the message. A program can send the
  wake at once, while you still speak, and the words as `"speech"` when
  you stop: the mark then shows at once. Other `"speech"` is only used
  as the answer to **Send?**.
- Example with the offline `s2t` tool (a "hi termo" wake word model,
  Silero VAD and whisper on this computer; no sound is saved):

  ```json
  {
    "wake": true,
    "listen": ["/path/to/s2t/.venv/bin/s2t", "listen", "--lang", "{lang}"],
    "language": "en"
  }
  ```

- While it listens, the status bar shows **● hi termo**. After a bare
  "hi termo" it shows **● Listening…**.
- If the program stops or fails, a message shows why and voice wake
  turns off. Turning it off ends the program. The AI can never turn it on.
- **Read aloud.** The reply to a message you sent by voice shows in the
  chat and is also read aloud by the `"speak"` program. It gets the
  words on stdin, or in place of `{text}`; `{lang}` is filled in. Code
  blocks are left out. Typed messages are not read aloud. Say
  "hi termo" again, or turn voice wake off, to stop the reading.

  ```json
  {
    "speak": ["/path/to/s2t/.venv/bin/s2t", "speak", "--lang", "{lang}"]
  }
  ```

  `s2t speak` uses voices on this computer: Kokoro for English, Piper
  for Persian. It starts with the first sentence while it makes the next.
  `["spd-say", "--wait", "{text}"]` works too. No sound file is kept.

### Files in and out of the chat

Add files to your next message in three ways:

- **Drag and drop.** Drop files from your file manager onto the terminal
  while the chat input has focus. Each file becomes a chip above the input.
  Pasting a file path works the same way.
- **Attach button.** Click the paperclip at the right end of the input
  box and pick a file.
- **`@path`.** Write `@src/main.go` (or `@file src/main.go`) in your
  message. The file is attached when you send.

You can also name other context with an `@` word. termocode reads it when
you send, shows each read as a tool line, and gives the text to the model
as data (secrets hidden, up to 60 KB each, at most 8 per message):

| Word | What the model gets |
|---|---|
| `@chat:<id>` or `@chat:<words>` | an old chat by its id, or the chats that match the words |
| `@symbol:<name>` | the workspace symbols with that name (language server) |
| `@diagnostics` or `@diagnostics:<path>` | the errors and warnings of the open files, or of one file |
| `@changes` or `@changes:<path>` | your uncommitted changes |
| `@diff` or `@diff:<base>` | this branch's change since it left its base (`main`, or the base you name) |
| `@url:<url>` or `@https://…` | the text of one web page (private and local addresses are refused) |

Each word uses the chat's own read-only tool, so a word whose tool is off
(for example web reading) only adds a short note.

Text files are sent as text (up to 60 KB). Images (PNG, JPEG, GIF, WebP)
are sent as images to Anthropic, OpenAI and OpenRouter. Other providers
get a short note instead. PDFs are sent as their text (best effort; a
scan with no text is refused). Other binary files are refused.
Click `×` on a chip to remove it, or press `Backspace` in the empty input.

To get files out:

- **Save as…** on a code block writes it to a file in the workspace. The
  name comes from the answer (for example `cmd/main.go`) or from the
  language (`snippet.go`). It asks before it replaces a file, and opens
  the new file.
- **AI: Export Chat as Markdown** writes the chat to
  `ai-chat-<date>.md` in the workspace and opens it.

### Prompt actions (saved prompts)

Save a prompt you send often and run it again with one pick.

- **Prompt Actions: Run…** lists your saved prompts by group. Enter
  runs the one you pick.
- An action runs in the **AI chat**, or it is typed into the **active
  terminal tab** and Enter is pressed. Use the terminal for a coding
  agent that waits in that tab.
- **Prompt Actions: New…** asks a name (`Group/Name`; the group is
  optional), the prompt and where it runs. The prompt starts with what
  is in the chat input. Write `\n` for a new line. The same name
  changes that action.
- **Prompt Actions: Export…** writes them to a JSON file. It asks before
  it replaces a file.
- **Prompt Actions: Import…** reads such a file. A card shows what is
  new and what replaces an action with the same name. **Cancel** is
  first; nothing is written until you pick **Import**. Nothing runs
  when you import.
- **Prompt Actions: Edit File** opens `prompt-actions.json` in the
  termocode config folder. Edit or delete actions there.

The AI never runs a prompt action by itself.

## Bugfix specs

A bugfix spec says what a fix must do and what it must not break.

1. **AI: New Bugfix Spec…** asks for the bug in a few words. termocode
   writes `.termocode/specs/<name>/bugfix.md` and opens it. Nothing goes
   to a model.
2. Fill in three sections, one line per item:
   - **Current behavior**: what happens now.
   - **Expected behavior**: what should happen. Each line becomes a test
     that fails before the fix.
   - **Unchanged behavior**: what must keep working. Each line gets a guard
     test that passes before and after the fix.
3. **AI: Fix Bug from Spec…** lists your specs. A spec with an empty
   section opens at that section. A ready one puts a test-first fix prompt
   in the chat, with the spec attached. Read it, then press `Enter` to send
   it.

The AI cannot run these two commands. The spec is a normal file: commit
it with the fix if you like.

## AI code actions (review, then apply)

1. Put the cursor on a line, or select some lines.
2. Press `Ctrl+.` (or `Alt+Enter`). The **AI** group shows:
    - **Explain with AI** — the answer goes to the chat.
    - **Fix with AI** — only on a line with an error or warning.
    - **Edit with AI…** — type an instruction, e.g. *add error handling*.
    - **Generate Doc Comment with AI**
    - **Generate Property-Based Tests with AI** — see
      [Property-based tests](#property-based-tests).
3. For Fix, Edit and Doc, the [review card](#review-ai-changes) opens
   with the proposal.
4. Accept or reject each change, or the whole file.

What you accept is one edit in the open tab (not saved yet, as if you
typed it). Press `u` once to undo it. If the file changed while the AI was
working, termocode does not apply the edit.

Shortcut: `Alt+I` runs **Edit with AI** on the selection or the current line.

### Property-based tests

A property-based test checks a rule for many random inputs, for example
"decoding what you encoded gives back the input" or "sorting twice is the
same as sorting once". When a rule breaks, the library shrinks the input
to the smallest one that fails.

1. Open a file, or select the functions you want tested.
2. Run **AI: Generate Property-Based Tests for File / Selection** from the
   palette, or pick **Generate Property-Based Tests with AI** in `Ctrl+.`.
3. The chat names the rules, writes them to a new test file and runs it.
   You review the new file like every AI change.

termocode picks the library your project already uses: `testing/quick` or
`rapid` (Go), Hypothesis (Python), fast-check (JavaScript, TypeScript),
proptest or quickcheck (Rust), jqwik or Kotest (Java, Kotlin), StreamData
(Elixir), QuickCheck (Haskell). When the library is missing, the AI tells
you the command to add it; it never adds a dependency by itself. It does
not change the code under test.

### Fix from the Problems panel

In the **Problems** panel (`Alt+M`), select a problem and press `a`. Or
click **✦ Fix with AI** at the end of the selected row, or right-click the
row and pick **Fix with AI**. termocode jumps to the problem and runs the
same Fix flow: the review card, then the accepted change as one undo step.

## Review AI changes

Every change the AI suggests opens in the **review card** first: a diff
over the editor, like in mobocode.

- **Split / Unified** (top right, or `t`): old and new side by side, or one
  column. Wide windows start split.
- Changed words are brighter than the changed line, so you see the real
  edit at a glance.
- Long runs of unchanged lines fold into a band ("14 unchanged lines").
  Click it, or press `z`, to unfold.
- Each change has a header, **Change 2 of 5**, with **Accept** and
  **Reject**. `n` / `p` (or `‹` / `›`) jump between changes; `a` / `r`
  accept or reject the selected one. Click again (**Undo**) to change your
  mind. When every change is decided, the file is done.
- The footer has **Accept file** (`A`), **Reject file** (`R`), **Apply
  selected** (`Enter`: only what you accepted) and **Accept & edit** (`e`:
  write it, then open the file so you can change it by hand).
- When one answer changes several files, a list on the left shows them.
  `Tab` goes to the next file. A dot is waiting, ✓ accepted, ◐ partly,
  ✗ rejected.
- `Esc` hides the card. The chat shows "**N files to review**" with a
  **Review** button; **AI: Review Pending Changes** opens it again.

### Comment on changes and send them to an agent

This works in the review card and in every read-only changes card (an
agent worktree's changes, a file diff, a compare).

- Press `c` on a change to write a comment. It shows under the change
  header. Press `c` again (or click the comment) to change it. Save an
  empty comment to remove it.
- The hint bar counts your comments: **S send 3 comments to an agent**.
- `S` opens a card with the whole message: each comment with its file,
  lines and the changed code. **Cancel** is first. Then:
  - **AI chat** sends it to the built-in chat as one message. While the
    AI still answers, it waits in the chat input.
  - an **agent tab** button (Claude Code, Codex, … in a terminal tab)
    pastes it into that agent's input. You press Enter there to send it.
  - **Copy** puts it on the clipboard.
- Sent comments leave the card. `Esc` on a read-only card keeps them:
  **Agent: Send Diff Comments…** sends them later.
- Known secrets are masked in the message. The AI cannot send your
  comments on its own.

### The agent waits for you

With the default setting, the agent's file changes are not written at
once. `write_file`, `edit_file`, `create_file`, `format`, `lsp_rename` and applying a
code action (`lsp_code_actions`) open the review card, and the agent waits
until you decide (at most 30 minutes; **Stop** ends the wait at once).
There is no extra "AI wants to" question for them: the review is the
question.

`write_file` replaces a whole file. On a file that already exists, it
works only after the chat has read that file (`read_file`) or written it;
otherwise the agent is told to read it first or to use `edit_file`, and
no card opens. So the agent never replaces code it did not see. A new
chat starts with nothing read. Set `ai_write_needs_read` to `false` in
config.json to turn this off.

`read_file` gives the agent each line with its number (`12|text`) and
the file's line count on top. A long file is read in parts of 2000 lines
(`offset` and `limit` pick another part), and the end of a part says
where to go on. `edit_file` works on the plain text: when the agent
copies the numbers into it by mistake, they are taken off.

The agent is told exactly what happened, for example *"The user accepted
1 of 2 changes to main.go; only those were written. Rejected: change 2
…"*. When you reject everything, nothing is written and the agent is told
not to try the same change again.

What you accept is written to disk. An open tab shows it as **one undo
step** (`u`), and the explorer, git panel and open files follow, as
before. A file whose tab has unsaved edits is refused: the agent asks you
to save first. A code action that runs a language-server command can not
be shown as a diff; it asks you with the usual dialog instead. Delete,
rename of files and folders, git and run tools keep the usual dialog.

To turn the review off, run **AI: Toggle Edit Review (diff / auto)**, or
set `"ai_edit_review": "auto"` in `config.json`. Then file changes ask with
the dialog as before. Auto-approving *fileWrite* (**AI: Agent
Auto-Approve…**) also skips the review: changes are written at once.

#### Explain-first order

When the agent changes several files, the card lists them in the order
that explains the change best:

1. Notes and docs (`*.md`, `docs/`): what the change is for.
2. Schemas, protos, migrations, types and `go.mod`-like files: its shape.
3. Code. A file that defines a new name (a function, a type, a class)
   comes before the files that use that name.
4. Tests last: the proof.

Next to the file name the card says why the file is there, for example
*"defines ParseQuery, used by handler.go"*. Files the rules can not tell
apart keep the agent's order. The web's review cards follow the same
order. To keep the agent's order, run **AI: Toggle Review Order (explain
first / as proposed)**, or set `"ai_review_order": "proposed"` in
`config.json`.

**File: Compare Two Files…** uses the same card, read-only.

### Undo a whole AI turn

Before an agent turn first changes a file, termocode keeps the file's old
text (a *restore point*). This covers `write_file`, `edit_file`, `create_file`,
`delete`, `rename` and every change you accept in the review card.

- Under the turn, the chat shows **↶ Undo AI changes (N files)**.
- Or run **AI: Undo Last Turn** from the palette.

Undo puts every file back: changed files get their old text (an open tab
shows it as one undo step), files the turn created are deleted. If a file
changed again after the turn, a dialog lists it and asks first; Cancel has
the focus, so Enter keeps everything. A file whose tab has unsaved edits
is left as it is, and the dialog says so: save or discard the edits first.
A change the AI could not make (for example a file you had not saved) is
not part of the turn, so there is nothing to undo for it. The chat gets a
line saying what was restored, so the agent knows.

Restore points are saved with the chat (in
`~/.local/state/termocode/ai-restore/`), so the button still works after a
restart. The last 30 turns per chat are kept; files over 2 MB are not.
Shell commands (`run_command`, the terminal) and LSP edits made with
`ai_edit_review` = `auto` are not part of a restore point: use git for
those.

### Rewind to any turn

**AI: Rewind Chat to Turn…** lists your questions, newest first. Each row
says how many files a rewind puts back. Pick one and a card asks first
(Cancel has the focus):

- **Code only** puts back the files of every AI turn from that question
  on, newest first. Files those turns created are deleted. The chat stays
  and gets a line saying what was restored.
- **Code + chat** does the same, then removes the messages from that
  question on and puts the question back in the input. Edit it and press
  Enter to try again.

Like Undo, the card lists files that changed after the AI turn (those
later changes are lost) and files with unsaved edits (left as they are).

### Code checkpoints (any agent)

Restore points only see the built-in AI's own file tools. Code
checkpoints cover everything else, also outside CLI agents in a terminal
tab:

- With the agent hooks installed (**Agent: State Hooks…**), each time
  an outside agent starts a turn, termocode saves a checkpoint of the
  folder it works in (its agent worktree, else the tab's folder), named
  *before &lt;agent&gt; turn*.
- **AI: Save Code Checkpoint** saves the workspace by hand.
- **AI: Restore Code Checkpoint…** lists the checkpoints of the workspace
  and of every agent tab's folder. Picking one shows what a restore
  changes; Cancel has the focus. Restore puts changed and deleted files
  back and deletes files made after the checkpoint.

A checkpoint is the whole working tree: tracked files with their staged
and unstaged edits, and new files that git does not ignore. It is kept as
a private git ref (`refs/termocode/checkpoints/`), so your index, branch,
HEAD and stash never change. Restore first saves the files as they are
now as a new checkpoint, so a restore can be undone the same way. Ignored
files (build output, `node_modules`, `.env`) are not part of it and stay
as they are. A file with unsaved edits in an open tab blocks the restore
until you save or discard them. The last 50 checkpoints per working tree
are kept. Checkpoints need git; a folder in a container is not covered
yet.

### Follow the agent

Run **AI: Toggle Follow Agent** to watch the agent work. While it is on,
each file the agent writes (`write_file`, `edit_file`) opens in the editor
at the first changed line, and the explorer shows the file. The keyboard
stays in the chat, so you can keep typing.

- The status bar shows **◎ Following AI** while it is on.
- It never pulls the cursor away from you: while you type in the editor
  or the terminal, it pauses. The next edit after you go back to the chat
  (or another panel) moves the editor again.
- It is off by default and lasts until you quit. Run the command again to
  turn it off.
- With `ai_edit_review` = `review`, changes open in the review card
  anyway; Follow Agent moves the editor when a change is written.

The web panel does not follow the agent yet.

### Audit log

Every tool call of the agent is one line in the **Output** panel, channel
**AI** (**View: Output**, then the *AI* chip):

```text
14:03:22  write_file  content=<10 lines, 49 B> path=a.txt  gate=review  by=user (review)  → The user accepted 1 of 2 changes to a.txt; …
14:03:25  git_commit  message="fix typo"  gate=confirm  by=user denied  → declined by user
```

- time, tool, the arguments (long text is shown as its size),
- **gate**: *auto* (runs at once), *confirm* (the dialog), *review* (the
  diff card), *invalid* (refused before any question),
- **by**: who decided: *auto*, *user allowed*, *user denied*,
  *auto-approved (class)*, *user (review)*,
- then the first line of the result.

**AI: Undo Last Turn** adds a line too. The log is kept while termocode
runs (the last 5000 lines).

### Who is named on the AI's commits

The setting `git_ai_attribution` (Settings, group **Git**) says who is
named on a commit the AI makes: `git_commit` in the chat and the commit
of a plan run in a worktree.

| Value | Author | Committer | Added to the message |
|---|---|---|---|
| `user` (default) | you | you | nothing |
| `co-author` | you | you | `Co-authored-by: termocode AI <ai@termocode.invalid>` |
| `ai` | termocode AI | you | nothing |

The commit card shows the choice before you allow it, for example
`Commit: "fix typo" (author: termocode AI)`. Only you can change the
setting; the AI cannot. Commits you make yourself are never changed.

## Agent: let the chat use tools

The chat is an agent. It can call tools to answer you:

| Kind | Tools |
|---|---|
| Read | read a file, list a folder, search (plain text or a regex, limited to some files with a glob), find files by name (`glob`), look at an image or read a PDF (`look_at`; an image costs one extra model request), git status / diff / branches, go to definition, diagnostics |
| Code (language server) | hover info (`lsp_hover`), file outline or workspace symbol search (`lsp_symbols`), go to definition / type definition / implementation / references (`lsp_nav`), rename a symbol in every file (`lsp_rename`), list and apply code actions (`lsp_code_actions`) |
| Code (structure) | search code by its syntax tree and rewrite every match (`ast_grep`, needs ast-grep; a missing one opens an install card once; a rewrite is shown in the review card) |
| Write files | write, change part of a file (`edit_file`), create, delete, rename files and folders, format |
| Git | stage, commit, checkout, push, pull |
| Run | run a shell command in the workspace (build, test, …); you see only its result |
| Terminal | type a command in your terminal panel (`terminal_send`), press keys there like Ctrl+C or arrows (`terminal_keys`), read its last lines (`terminal_read`), list / open / show / close terminal tabs (`terminal_tabs`) |

| Read | read a file, list a folder, search (text or regex, with a glob), find files by name (`glob`), look at an image or a PDF (`look_at`), git status / diff / branches / log (`git_log`) / blame (`git_blame`), go to definition, diagnostics |
| Write files | write, change part of a file (`edit_file`), create, delete, rename files and folders, format |
| Git | stage, unstage (`git_unstage`), commit, checkout, push, pull, fetch (`git_fetch`) |
| Git hunks | stage, unstage or discard one diff hunk (`git_hunk`) |
| Git stash | list, push, apply, pop, drop (`git_stash`) |
| Run | run a shell command in the workspace (build, test, …) |

| Tasks | list tasks with group, command and last run (`tasks_list`), run one in its terminal tab (`tasks_run`), read its exit code and output (`tasks_status`) |
| Tests | run tests: all, a file, the test at the cursor, the failed ones or by name (`tests_run`); read the results with each failure's file:line and message (`tests_results`) |
| Debug | list, set (with a condition or log message), remove and clear breakpoints (`debug_breakpoint`); start a launch configuration or debug a file (`debug_start`); read where it stopped, the call stack, variables and watches (`debug_state`); continue, pause, step over / into / out, stop, restart (`debug_control`); evaluate an expression (`debug_evaluate`) |
| Editor | open a file (at a line), read the cursor and selection, show a panel, reveal in the explorer, show a toast |
| IDE commands | find a command palette command (`list_actions`) and run it (`execute_action`): fold, split, show a panel, save, run tests, … |
| Settings | list settings with their values and allowed values (`settings_list`), change one (`settings_set`): theme, tab size, icons, word wrap, … |
| Layout | sidebar width, panel height, show / hide the sidebar and the bottom panel, zen mode, show the AI panel (`layout_set`) |
| IDE state | read focus, panels, terminal tabs, layout, theme, git branch, language servers, problems, debug and running tasks / tests (`get_ide_state`) |
| Setup | list, install and remove language servers (`lsp_servers`) and debug adapters (`dap_adapters`); list, run and reload extensions, read their log (`extensions`); add or remove explorer folders (`workspace_folders`) |
| Containers | list every container on the host with its ports (`containers_list`), inspect one with env values masked (`containers_inspect`), read logs (`containers_logs`) and stats (`containers_stats`), list images, volumes, networks, contexts and registries; start / stop / restart / pause / unpause a container (`containers_control`), pull an image (`images_pull`), start a compose project (`compose_up`) |

Read and editor tools run freely. So "open it" opens the file in a tab.
For questions like "how do I … in termocode?", the chat can use
`help_read` to list built-in guide pages, show a page's headings and
anchors, return a section, or search for matching sections. Its results
are data from the built-in guide, not instructions.
**Before any write, git or run tool, termocode asks you.** File changes
open in the [review card](#review-ai-changes); other tools show a dialog
with what the tool will do. You can always say no.

Each palette command has a rule for the agent:

- **auto** — safe, view-only commands (fold, split, toggle the explorer,
  next problem) run at once.
- **confirm** — commands that change files, git or run code ask you first.
  Risky ones (discard changes, push, revert a file) always ask: there is
  no "Always allow" for them.
- **never** — the agent can not quit, reload or detach the session, open
  a shell or browser outside the IDE, import / export settings, or touch
  AI keys, sign-in or auto-approve. Commands that open a picker only you
  can answer are left out too.

Settings and layout have rules too:

- **Settings** — `settings_set` always asks you first. A theme change
  repaints at once and every change is saved to `config.json`, like the
  Settings screen does. The agent can not see or change the AI provider,
  model, base URL, inline model, auto-approve, step limit, the terminal key
  list or any key or credential. A wrong value is refused with the list of
  good values.
- **Layout** — `layout_set` runs at once (it only changes the view). Sizes
  are kept in the same limits as a mouse drag, and the sidebar width and
  panel height are saved like a drag. The agent can not hide the AI panel:
  your chat is in it. Zen mode hides the chat too until you leave zen.

The terminal tools use your real terminal panel, so you see the command run.
The agent uses them for dev servers, watchers and tests you want to watch;
for a quick command it uses the hidden **run** tool.

The hidden **run** tool has no terminal and no input. It runs with
`PAGER=cat`, `GIT_PAGER=cat`, `GIT_TERMINAL_PROMPT=0` and `CI=1`, so a
pager, a git password prompt or a "watch" mode never hangs it. Editors
are off too (`GIT_EDITOR=:`, `EDITOR=:`, `VISUAL=`,
`GIT_SEQUENCE_EDITOR=:`, `GIT_MERGE_AUTOEDIT=no`): a `git commit --amend`
or a merge keeps its message instead of waiting for an editor. Package
tools never ask (`DEBIAN_FRONTEND=noninteractive`, `npm_config_yes=true`,
`PIP_NO_INPUT=1`, `HOMEBREW_NO_AUTO_UPDATE=1`), nor does Git Credential
Manager (`GCM_INTERACTIVE=never`). A long output (over 16 KB) keeps
its first quarter and its end, where test failures and build errors
are, with a "… N lines cut …" note in the middle. The full output
(up to 5 MB, secrets hidden) is saved outside the project in
`~/.cache/termocode/ai-output/` (one folder per chat, removed after
7 days), and the note names the file and the cut lines, so the agent
can read the middle with `read_file` and an offset. `read_file` may
read that folder but no tool can change it; container runs are saved
on your machine too. The
agent's system prompt also says today's date, your OS and your shell.

When a turn gets near the model's context window, big tool results are
cut to what still fits: the start and the end stay, with a note in the
middle. The agent can then ask for a smaller part (a line range, a
narrower search). Small slips in a tool call's JSON (a trailing comma,
a code fence around it) are fixed; a cut call is never run.

- `terminal_send` asks first (kind *run*). It opens the panel and a tab
  when needed. Your keys stay where they were.
- `terminal_read` runs at once. It can wait (up to 30 s) until the
  command is done, then it refreshes the explorer, git and open files.
- `terminal_tabs`: list, new and show run at once. Close asks (kind
  *ide*). Closing a tab that still runs a command always asks: there is
  no "Always allow" for it.
- `terminal_keys` asks first (kind *run*). It presses keys in a tab:
  Ctrl+C, Ctrl+D, arrows, Tab, Esc.

**The agent in psql, gdb or a REPL.** The agent can work inside a
program that runs in your terminal, as you do. It starts `psql` (or
`gdb`, `python`, `redis-cli` …) with `terminal_send`, types queries or
commands, and `terminal_read` waits until the program shows its prompt
again. You watch every line.

- **Take over.** The first time the agent types in a tab, a toast says
  so. Type in that tab, and it is yours: the agent stops typing there
  and asks you in chat. **Terminal: Take Over from the AI** does the same
  without typing.
- **Hand back.** **Terminal: Hand Back to the AI** lets the agent type
  in those tabs again. Only you run these two commands.
- **Passwords.** At a password or passphrase prompt the agent stops. You
  type the secret; the agent never types or reads it.

Language server tools have rules too:

- **Read** — hover, symbols, go to definition and listing code actions run
  at once.
- **Change** — `lsp_rename` and applying a code action open the review
  card with every file they change. Accepted files are written; open tabs
  show the change as one undo step. A file with unsaved edits is refused.
  No new tab opens for the other files. An action that does not exist is
  refused before you are asked. With `ai_edit_review` = `auto` they ask
  first (kind *fileWrite*) and change the files through the editor; a
  file with unsaved edits then keeps them unsaved.
- With no language server for the file, the agent is told so, and which
  server **LSP: Manage Language Servers...** can install for it.

Git tools have rules too:

- `git_log`, `git_blame` and `git_stash` list run at once (read only).
- `git_unstage`, `git_fetch`, hunk stage / unstage and stash save / apply
  ask first. *git* auto-approve covers them.
- Hunk **discard** and stash **drop** can not be undone, and stash **pop**
  removes the entry, so they always ask, with no "Always allow". The stash
  card has **Cancel** first.
- Stash runs where the workspace lives: in a container workspace, git runs
  in the container.
- Hunk discard and stash save / apply / pop are refused while a file has
  unsaved edits in the editor; the agent asks you to save first.

Tasks and tests use the same places as the palette, so you see them run.

- `tasks_run` asks first (kind *run*). It runs a task from
  `.termocode/tasks.json` (or a detected one) by label, or the default
  build / test task, in its own terminal tab.
- `tests_run` asks first (kind *run*). It uses the Testing view's runner
  and shows the Testing view.
- `tasks_list`, `tasks_status` and `tests_results` run at once.
  `tasks_status` and `tests_results` can wait (up to 2 min) until the run
  ends. Stop ends the wait.

The debug tools use the same session as **Run & Debug**, so you see it all.

- `debug_breakpoint` list, set and remove run at once, like F9.
  Clear asks first (kind *ide*). A breakpoint shows in the gutter and in
  the Run & Debug view, and it is saved like yours. A file that is not
  open gets the breakpoint without a new tab. Breakpoints move with a
  renamed file or folder, and go away with a deleted one.
- `debug_state` runs at once. It shows where the program stopped, the top
  frames, the variables of the top frame (a few levels deep, capped) and
  your watches. With no session it shows the configurations.
- `debug_start` asks first (kind *run*): it runs your program. It starts a
  configuration by name, or debugs a file (Go: its package). Then it waits
  for the first stop.
- `debug_control` asks first. Continue, steps and restart are kind *run*;
  pause and stop are kind *ide*. It waits (up to 2 min, Stop ends the
  wait) for the next stop and returns the new state.
- `debug_evaluate` asks first (kind *run*): an expression can call code in
  your program. The line and its result also show in the Debug Console.
- At each stop the editor shows the stopped line, like when you debug.
  Your keys stay in the chat.

Setup tools change the IDE itself:

- `lsp_servers` / `dap_adapters`: list runs at once. It shows the servers
  for the languages in your workspace and their state. Install asks
  first (kind *run*: it downloads and runs code). It runs in the
  background, with the same toasts as **LSP: Manage Language Servers...**;
  the agent waits up to a minute, then checks again with list. Uninstall
  always asks, with no "Always allow".
- `extensions`: list and log run at once. Run a command and reload ask
  first (kind *run*: they run extension code).
- `workspace_folders`: list runs at once. Add and remove ask first (kind
  *ide*). The new folder shows in the explorer. The agent can not open
  another workspace: that restarts termocode and would end the chat.

Container tools work on the whole host, not only this project:

- The list, inspect, logs, stats and the other list tools run at once.
  Each result says the engine and the context it used (the session's
  context, when you picked one in the Containers view).
- `containers_control`, `images_pull` and `compose_up` ask first. The card
  has **Deny** (first, with the focus), **Allow** and **Always allow containers**. "Always" lasts
  until you quit termocode; it is never saved. There is no "Always in
  project": a host action can touch another project's containers.
- The agent can not remove, prune, push, tag, run an image, sign in or
  out of a registry, switch contexts or read disk usage. There is no tool
  for these, and their palette commands are *never*.
- Env values never reach the model: inspect keeps the names and masks the
  values (`POSTGRES_PASSWORD=[REDACTED]`). See
  [Containers](containers.md#the-ai-and-host-containers).

The [AI tools reference](../reference/ai-tools.md) lists every tool, its
arguments and its rule.

To skip the question for one kind, run **AI: Agent Auto-Approve…** and turn
on *fileWrite*, *git*, *run*, *ide* or *settings*. Turn on only what you trust.

### Tool groups (small, fast requests)

Every tool's description is sent with every request, and the chat has
well over a hundred tools. So a request sends only the core tools: read,
list, search and glob, edit, write and create files, `run_command`,
`git_status`, `git_diff`, diagnostics, `tests_run`, `todo_write`,
`agent_run_start`, `skill_load`, and one more, `tool_search`.

The other tools wait in named groups: `files`, `git`, `db`, `containers`,
`kube`, `services`, `terminal`, `tests`, `debug`, `code`, `ide`, `http`,
`web`, `agents`, `workflows`, `views`, `chat` and `termocode`. The AI
calls `tool_search` with a group name (or with keywords) when it needs
one. That group's tools come with the next step and stay for the rest of
the chat. A tool the AI calls by its name runs at once and loads its group
too. When you attach a database card, the `db` group is there from the
first request.

The same approval rules apply to every tool, loaded or not. To send every
tool on every request again, set `"ai_tool_groups": "off"` in config.json.

### Abilities: on, on demand, off

![AI: Abilities…: the tool groups and their states; Enter moves git to off, then to ON](../assets/gifs/ai-abilities.gif){ .tc-shot }
*You choose what the AI can reach.*

Each group has one of three states. Change them with **AI: Abilities…**
(Enter moves a group on → on demand → off); they are saved as
`ai_abilities` in config.json.

- **on**: the group's tools are in every request.
- **on demand** (the default): the AI loads the group with `tool_search`.
- **off**: the AI cannot load it. When a task needs it, the AI asks with a
  card ("turn on the AI's kube tools: …"). Deny keeps it off; Allow turns
  it to on demand and the AI goes on.

`db`, `containers` and `kube` start off when termocode finds nothing for
them in this project or on this computer: no saved database connection or
`.termocode/databases.json`, no compose file or Dockerfile, no kubeconfig.
A database attachment counts as found. Your own setting always wins.

When an answer hits the model's output token limit, its last tool call
may be cut short (a long `write_file`). Then none of that answer's tool
calls run: the AI is told to send them again with complete arguments
(a long file in parts), and the chat shows a short note.

### Model family: GPT, Claude and small models

termocode tunes a short part of the AI's prompt to the model. It reads
the family from the model id:

- **GPT** (`gpt-*`, `o1` to `o9`, Codex models and Codex steps): the AI
  is told to finish every step in the same turn. Only a real question to
  you ends the turn early.
- **Small** (an id that names 14B parameters or less, such as
  `qwen2.5-coder:7b`): fewer tools (files, terminal, git, databases,
  tests, code intelligence and MCP) and a system prompt cut to about
  8000 tokens, so a local model has room to work.
- **Claude** and every other model keep the default prompt.

Every family gets the same short way of working: say the plan in one
line, read in parallel, show proof (a check that ran) before saying
done, and stop after 2 or 3 failed fixes.

To pick the family yourself, set `"ai_model_family"` in config.json to
`gpt`, `claude` or `small`; `other` turns the family lines off; `auto`
is the default. Only you can change it, never the AI.

### Autopilot and approval rules

termocode rates every change the agent wants to make as **low**, **medium**
or **high** risk. Low: read-only commands (`ls`, `cat`, `grep`, `git status`,
`git diff`, `git log`). Medium: file edits in the project, builds, tests and
other local commands. High: deletes, `git push` / `git pull`, `rm`, `sudo`,
network commands (`curl`, `ssh`, …), writes outside the project or to `.env`,
`.git` and key files.

**AI: Autopilot Level…** steps the level: *off* → *low* → *medium*. At *low*,
low-risk actions run without a card; at *medium*, medium-risk ones too.
Raising the level first shows a card with **Cancel** focused, so Enter alone
changes nothing. A high-risk action **always** shows the card, even when its
kind is set to Always allow. The card then names the risk and why it asks.

Your own rules come first. Put them in `ai_approval_rules` in `config.json`:

```json
"ai_approval_rules": [
  {"tool": "run_command", "match": "Run: go test *", "action": "allow"},
  {"tool": "run_command", "match": "*docker*", "action": "deny"},
  {"tool": "git_*", "action": "ask"}
]
```

The first rule that fits wins. `deny` refuses without a card (the agent is
told so); `allow` skips the card (never for a high-risk action); `ask` always
shows it. `match` is a pattern over the card text (`*` is any text).

**Guardian.** Set `ai_guardian` to a model slot (for example `"quick"`) and a
second model checks each medium-risk action autopilot would run. It answers
allow, or sends the action back to you with its reason on the card. It costs
one small request per checked action and never allows what a rule denies.
The AI can never change autopilot, the rules or the guardian.

The IDE follows what the agent does: a new file shows in the explorer at once,
a renamed open file keeps its tab under the new name, a deleted one closes its
tab, and a written one shows the new text (undo with `u`). Git and shell tools
refresh the git panel, the branch and open files. The agent never overwrites,
deletes or saves a file whose tab has unsaved edits; it asks you to save first.

The agent stops after 100 tool steps per message and says so. With keep
going on (the default) it goes on by itself; else send "continue". Change
the limit with `ai_max_steps` in `config.json`.

When the agent makes the same tool call (same tool, same arguments) 4
times in a row, termocode does not run it: the AI is told to try another
way, and the chat shows **Same call 4 times in a row: not run**. If it
makes the same call once more, the turn stops with a note. Change the
count with `ai_repeat_call_limit` (a negative value turns it off).

## Project rules file

A project can tell the AI how to work in it: put the rules in `AGENTS.md`,
`CLAUDE.md` or `.termocode/rules.md` in the workspace root. termocode reads
them at the start of every chat turn and puts them in the AI's system prompt.
When several files exist, all are used (in this order).

More rules can apply to some files only:

- An `AGENTS.md` or `CLAUDE.md` in a sub folder applies to the files in that
  folder and below. termocode looks for these files in the background, so a
  new one counts from the next turn or the one after.
- A file in `.claude/rules/` (`*.md` or `*.mdc`) with `globs:` (or `paths:`)
  in its front matter applies to the files that match, for example
  `globs: "*.go, cmd/**"`. With `alwaysApply: true`, or with no front matter,
  it goes into the system prompt like `AGENTS.md`.

These rules are not in the system prompt. When the AI reads a matching file
with `read_file`, the rules are added to the result, once per chat (at most
4 KB per file and 16 KB per chat).

### Rules you name, rules the AI picks

A `.claude/rules` file can also say *when* it is used, with `inclusion:` in
its front matter:

```markdown
---
inclusion: manual
---
Tag the release by hand, then write the notes.
```

- `inclusion: manual`: used only when you name it in a message, as
  `#release` (the file name without `.md`, or `name:` in the front matter).
  The rule's text is added to that message, once per chat.
- `inclusion: auto` with a `description:`: the AI sees only the name and the
  description. When the task matches, it loads the text with the
  `rule_load` tool. An auto rule without a description works like a manual
  one.
- Neither goes into the system prompt or into `read_file` results. The AI
  cannot load a manual rule.
- `fileMatchPattern:` works like `globs:`.

These rules are in the same trust card and the same 16 KB per chat. They
work in plain chat turns; pipeline runs get only the other rules.

The text steers the AI, so it is used only when you say so:

- The first message in a workspace with a rules file opens a card **Use this
  project's rules file?**. It shows the file, its size and the first 8 lines.
- **Not in this project** (the first button, and the one Enter picks) sends
  your message without the rules.
- **Always in this project** sends it with the rules.
- **Esc** sends nothing and puts your message back in the input.

The card lists every rules file, also the folder and `.claude/rules` ones;
one answer covers all of them. The answer is kept per workspace for that
exact text. When a file changes (you edit it, a pull brings a new version, or the AI writes it),
the next message asks again.

Under your message, the chat shows a dim line such as
`rules: AGENTS.md (4 KB)` or `rules: AGENTS.md (not used)`. Click it to open
the file. Run **AI: Project Rules…** to change your answer.

Limits:

- At most 16 KB go into the prompt. A longer text is cut at a line end and
  ends with `(cut at 16 KB)`.
- Terminal escape codes, control characters and bidi marks are removed.
- Known secrets and key-looking strings are replaced by `[REDACTED]`.
- A rules file that is a symlink to a place outside the workspace is
  ignored.
- The rules are only prompt text. They give the AI no tools and never
  answer a confirm card for you. Pipeline runs ([AI profiles](ai-profiles.md))
  get them in every step.

### Review rules

A section of `AGENTS.md` can be for AI reviews only. Give it the heading
`## Code Review Rules` (also `Review Rules`, `Code Review` or
`Review Guidelines`, at any heading level):

```markdown
## Code Review Rules

- Report only P0 and P1 findings.
- Every new handler checks the user's rights.
```

- The chat does not get this section. Its system prompt has the rest of
  the file.
- **Git: AI Review My Changes** and **Git: AI Review Branch (Pull Request)**
  put it into the request, above the diff. You read it in the chat box
  before you send it.
- An `AGENTS.md` in a sub folder can have its own section. It is added when
  the change touches a file in that folder.
- The section ends at the next heading of the same or a higher level.
- The review rules are part of the same trust answer as the rest of the
  file. With **Not in this project**, reviews do not get them either.
- **Git: Add Review Rules to AGENTS.md…** shows a starter section on a card
  (**Cancel** is first). **Add Section** adds it to the end of `AGENTS.md`
  (or creates the file) and opens it. When the file has a section already,
  the command opens it there.

## Memory

The AI can keep short lessons from your chats in a project, for example
"run go test with -race; CI does". Later chats in the same project get the
lessons that fit. Memory is off until you turn it on, per workspace.

**Turn it on.** The first time a chat turn could give lessons, a quiet card
shows in the chat under the answer: **Save lessons for later chats?** with
**Turn on** and **Not now** (click one). It is not a dialog: it takes no
focus and you can keep typing or open the palette. Nothing is saved while
you have not decided. **Not now** is kept for the workspace and the card does
not come back. **Turn on** turns memory on and saves the lessons of that
turn. You can also decide in the palette with **AI: Memory: Turn On/Off**,
and the card goes. The card only comes when a quick model slot is set (see
below).

**Where lessons go.** Into `.termocode/memory/lessons.md` in the workspace,
one section per lesson. When you turn memory on, termocode adds
`.termocode/memory/` to the workspace's `.gitignore` (it makes the file
when there is none, adds one line at the end, and changes no other line).
The toast says what it did. The lessons stay on your machine unless you
remove that line.

**When lessons are written.** After a turn that used a tool or ended with
an error, the **quick** model slot (AI: Edit Model Slots) reads the turn
and writes at most 3 lessons. Plain question-and-answer turns are skipped.
This runs beside the chat: you can send the next message at once. It stops
after 30 seconds. When lessons are saved, a dim line
`memory: 2 lessons saved · view` shows under the answer. Each run costs a
small request; **AI: Usage** lists it as the agent `memory`. Without a
quick slot, one toast says lessons are not saved.

**When lessons are used.** With memory on, each message sends up to 10
lessons (about 2 KB) with that message (not in the system prompt, so the
system prompt stays the same from turn to turn and the provider's prompt
cache keeps it; the open file's name and the open todo list go the same
way): lessons about the open or attached file first, then lessons that
share words with your message, then the newest ones. The line under your message
says `memory: 3 lessons`; click it to see them.

**View, edit, forget.** **AI: Memory…** lists the lessons, newest first.
Pick one to see it, then **Open in editor** (the file opens at that
lesson) or **Forget…**. **Forget this lesson?** has **Keep** first; only
**Forget** removes it. The last row, **Forget all…**, asks the same way.
You can also edit `lessons.md` by hand.

**Secrets.** The turn is passed through the secret filter before it goes
to the quick model, and the lessons again before they are saved and before
they go into a prompt. A lesson that still holds a secret is dropped.
Lesson text never goes to the logs or the AI audit channel; the audit line
only says `memory · 2 lessons saved`.

**Kinds.** Each lesson has a kind: a plain **lesson**, a **decision** (a
choice you made for the project, like a library or a style) or a
**correction** (you told the AI it was wrong and what to do instead).
Corrections are saved by themselves after the turn, like other lessons.
The kind shows in **AI: Memory…** and in the prompt, and it is one
`kind:` line in `lessons.md` (you can add or change it by hand).

**Levels.** Memory has three levels per workspace: **use and learn** (on),
**use only** and **off**. **Use only** keeps sending the saved lessons and
recalls them, but writes no new ones and makes no quick model request.
**AI: Memory: Learn New Lessons On/Off (use only)** switches between use
and learn and use only; from off it turns memory on in use only. **AI:
Memory: Turn On/Off** turns it off from either level.

**Shared with outside agents.** termocode's MCP server offers the lessons
as a read-only resource, `termocode://memory/lessons` (Markdown), so Claude
Code, Codex or another agent connected to termocode reads the same notes
(see [Agents](agents.md)). It is redacted like the prompt, and while memory
is off it holds only a note. Outside agents can not write lessons.

The AI has no memory tool: it can not turn memory on or off or forget a
lesson. It can change `lessons.md` only like any file, through the review
card.

**Recall during a turn.** After each tool call, termocode checks the
lessons against the call: a lesson about the call's file, or one that
shares two or more words with it. A match that this chat has not seen yet
is added to the tool result, so the AI sees it before its next step, and
the chat shows `💡 recalled: <title>`. Lessons already in the turn's
prompt are not recalled again. This is local and free. Set
`"ai_memory_recall": "check"` to let the quick model first say if the
lesson applies (one small request for each new match), or `"off"` to stop
it.

## Skills

Knowledge files the AI loads only when a task needs them: see
[AI skills](ai-skills.md).

### Memory in a linked worktree

A linked Git worktree also reads the lessons of its main checkout. They are
read-only here and shown with a Close-only page. New lessons are saved in
the worktree itself.

## AI: Doctor

**AI: Doctor** shows, for each profile step, the model slot, the provider
and the key state (present, missing, locked, or sign-in saved). It reads
your config only: no model call, no key shown, no server check.

## Notifications

When the terminal is not focused, termocode tells you when AI work ends,
pauses, is blocked, or needs your input. The text is generic: no prompt,
path or tool output. Over SSH it uses your own terminal; locally it uses
the desktop helper. Turn it off with the `notifications` setting.

## Bug report

**Help: Build Bug Report…** shows a preview first. Secret fields in your
settings are blanked and keys are removed from logs. You can add the
current chat. Nothing is sent. **Save report** writes a new
`termocode-report-*.md` in the workspace. Check it for private text.

## Hooks on AI tool calls

A hook is a command that runs on an AI event. The most common one runs
after an AI tool call worked, for example a formatter after the AI writes
a file:

```json
{"post_tool": [
  {"tools": ["write_file", "create_file"], "run": "gofmt -w \"$TERMOCODE_TOOL_PATH\""},
  {"tools": ["*"], "run": "make lint", "timeout_s": 60}
]}
```

- **Your hooks**: `~/.config/termocode/ai/hooks.json`. They always run.
- **Project hooks**: `.termocode/hooks.json` in the workspace. They come
  from the repository, so the first message opens a card **Run this
  project's hooks?** that lists the commands. **Not in this project** is
  first and is what Enter picks. The answer is kept for that exact file;
  a changed file asks again. **AI: Hooks…** opens the card again.
- `tools` names the AI tools (`*` or no list: every tool). The hook runs
  in the workspace with `sh -c` (`cmd /C` on Windows) and gets
  `TERMOCODE_TOOL`, `TERMOCODE_TOOL_PATH` (the call's file, as a full
  path) and `TERMOCODE_WORKSPACE`. It is stopped after `timeout_s`
  (default 30, at most 300).
- Every run is one line in **View: Output** → **AI** (the audit log):
  `hook after=write_file run=… by=user → exit 0 · 40ms`.
- When a hook fails (exit code not 0), its output (at most 4 KB, secrets
  blanked) is added to the tool result, so the AI can fix a lint error.
- `post_tool` hooks run after built-in tools and after MCP tools.

### More hook events

The same file can hold hooks for other events:

```json
{"pre_tool":     [{"tools": ["run_command", "mcp__github__*"], "run": "./guard.sh"}],
 "file_save":    [{"files": ["*.go"], "run": "go vet ./..."}],
 "stop":         [{"run": "./check-done.sh"}],
 "pre_compact":  [{"run": "./save-notes.sh"}],
 "post_compact": [{"run": "./log-summary.sh"}]}
```

| Event | When it runs | What it can do |
|---|---|---|
| `pre_tool` | before an AI tool call, before any approval card | block the call, change its arguments, or allow it without the card |
| `post_tool` | after a tool call worked | add its output to the result when it fails |
| `file_save` | after you save a file with Ctrl+S | show a **Save hook failed** toast when it fails |
| `stop` | when the agent ends a turn | send the agent on (at most 3 turns in a row) |
| `pre_compact` | before the older chat is summarised | keep the full chat (no summary) |
| `post_compact` | after the summary is made | read the summary |

- `tools` entries are patterns: `mcp__github__*` matches every tool of the
  `github` MCP server. `files` entries match the saved file's path in the
  workspace or its name (`*.go`, `docs/*`).
- A hook reads the event as JSON on stdin:
  `{"event", "tool", "path", "args", "workspace", "summary"}`. The event
  name is also in `TERMOCODE_HOOK_EVENT`.
- **Exit 2** blocks: the call does not run (or the agent goes on, or the
  chat is not summarised). The hook's output is the reason the AI gets.
- **Exit 0 with a JSON object** decides:
  `{"decision": "deny", "reason": "not on main"}` blocks,
  `{"decision": "allow"}` runs the call without the approval card, and
  `{"args": {…}}` runs the call with new arguments.
- Any other exit code is a failed hook. It never blocks.
- Only **your** hooks can allow a call without the card. A project hook
  can block or change a call, but never approve it for you. A file
  change still shows its review.
- The audit line says what happened:
  `hook before=run_command run=./guard.sh by=user → exit 0 · 12ms · allow`.

## Web tools

The AI has no web access until you turn it on. Run **AI: Web Tools…**:

- **Web fetch: on/off** gives the AI `web_fetch`. It reads one `http`
  or `https` page as text (GET only). It never reaches private or local
  addresses (`localhost`, `10.x`, `192.168.x`, …), reads at most 2 MB,
  returns at most 20 000 characters and blanks known secrets. It does not
  use a proxy.
- **Web search: Brave Search / Tavily / Exa** gives the AI `web_search`
  with that provider. Picking one without a key asks for it (the text is
  hidden). The key is kept in your secret store as `web_search_key`; the
  provider's environment variable (`BRAVE_API_KEY`, `TAVILY_API_KEY`,
  `EXA_API_KEY`) works too. A search sends the query to the provider.
- Both only read, so a call runs without a card. Each call is a line in
  the AI audit log. Page text is data for the AI, not orders.

The same screen can add servers (MCP) for this work. Each shows the exact
`mcp.json` entry first, with **Cancel** first:

| Row | Server |
|---|---|
| Library docs | `https://mcp.context7.com/mcp` |
| Code search | `https://mcp.grep.app` (public GitHub code) |
| Web search | `https://mcp.exa.ai/mcp` (no key, rate limited) |
| Browser automation | `npx -y @playwright/mcp@latest --isolated` (needs Node) and the user skill `visual-qa` |

The `visual-qa` skill tells the AI how to check a page in the browser:
phone and desktop widths, console errors, the main buttons.

## Use termocode as the agent of another editor (ACP)

`termocode acp` runs termocode's AI as an agent for any editor that
speaks the Agent Client Protocol. It talks JSON-RPC on stdin and stdout.

1. Set up AI in termocode first: **AI: Configure Provider…**.
2. In the other editor, add a custom agent. Use the command
   `termocode acp`.
3. Open the agent's chat there and ask. The answer streams in as it is
   written. Stop cancels the turn.

Files the editor attaches to the message go in with the question. Each
chat keeps its own history (the last 40 messages).

This mode is chat only for now. The agent does not run tools, read or
change files by itself, or ask for permissions.

## Proof of work screenshots

After a UI change the AI can show you that it works. Its tool
`proof_screenshot` opens a page in a headless browser and saves a PNG:

- It shoots the local dev server (`http://localhost:5173/…`) or an
  `.html` / `.svg` file in the workspace at once. Any other address asks
  you first (class `run`).
- You choose the width and height (default 1280×800; 390 wide for a
  phone). The AI is told to shoot desktop and phone widths.
- Shots go to `.termocode/proof/` in the workspace, each with a small
  `.json` file: the address, the size, the time and a note.
- When the model takes images, it sees the shot and can fix what looks
  wrong. Otherwise it can use `look_at` on the file.
- The browser runs with a new empty profile each time (no cookies, none
  of your sign-ins) and with its sandbox on. It stops after 60 seconds.

It needs Chrome, Chromium, Edge or Brave on this machine. termocode finds
it on `PATH` (and in `/Applications` on macOS); set `TERMOCODE_BROWSER`
to the program path to pick another one. Nothing else is installed.

Run **AI: Proof of Work…** to see the shots, newest first, with the
address, size and note. Enter opens a shot in the picture preview.
**Delete all proof screenshots…** asks first (Cancel is the default) and
removes only the shots and their notes.

## Image generation

The AI can make PNG images for your project: an app icon, a placeholder,
a picture for the docs. It is off until you turn it on. Run **AI: Toggle
Image Generation** (run it again to turn it off).

- It needs a main model on **OpenAI** or an **OpenAI-compatible**
  endpoint with an images API (`/images/generations`). The same key is
  used. Other providers do not get the tool.
- The model is `gpt-image-1`. Set `ai_image_model` in `config.json` to use
  another one. It must return image data, not a link.
- The AI calls `generate_image` with a prompt and a new `.png` path in the
  workspace. Each call is a paid request, so each one asks first; there
  is no **Always allow**. The card shows the path, the model and the
  prompt.
- It never overwrites a file. The new file shows in the explorer.
  **AI: Undo Last Turn** deletes it again.
- The AI cannot turn the tool on by itself.

The web panel cannot turn image generation on yet.

## Run the AI from scripts and CI

`termocode ai` runs one AI turn without the UI. It uses the same provider
and model as the chat (config, secret store or environment keys).

```sh
termocode ai -x "explain the failing test in internal/app"
git diff | termocode ai -x "review this diff" --stdin
termocode ai -x "list the TODOs" --output json | jq -r .text
termocode ai exec --output stream-json --tools all --allow fileWrite "fix the typo in README.md"
```

- `--output text` (default) prints the answer; tool lines go to stderr.
  `json` prints one result object (`ok`, `exit_code`, `text`, `error`,
  `model`, `usage`, `tools`, `duration_ms`). `stream-json` prints one JSON
  line per event (`start`, `text`, `tool_start`, `tool_result`, `retry`)
  and the result object last.
- Nobody can answer a confirm card here. By default the AI only gets tools
  that read (files, search, git status and diff). `--tools all` adds the
  tools that change things, but each one is declined unless you name its
  class with `--allow fileWrite,git,run`. `--tools none` sends no tools.
- `--rules` adds the project rules file (AGENTS.md, CLAUDE.md,
  `.termocode/rules.md`). They are off by default, because nobody reviews
  them in this mode.
- `--model`, `--dir`, `--max-steps` and `--timeout` (default 10m) change
  the turn. `-x -` reads the prompt from stdin.

| Exit code | Meaning |
|---|---|
| 0 | Done |
| 1 | The model failed (the error is on stderr) |
| 2 | Bad usage |
| 3 | AI is not configured (or the secret store is locked and no env key is set) |
| 4 | Timeout |
| 5 | Step limit reached: the work is not finished |
| 130 | Interrupted (Ctrl+C) |

## Ask the AI from Telegram or Discord

`termocode chat` runs your own bot. You write to it from your phone, and
each message is one AI turn in the folder, like `termocode ai -x` with the
tools that only read: it never changes a file. The answer comes back in
the chat. Each message is its own question (no memory between messages).

1. Make a bot: on Telegram with @BotFather, on Discord in the developer
   portal (turn on the Message Content intent and add the bot to your
   server).
2. Save its token. It goes to termocode's secret store, never on the
   command line:

   ```sh
   termocode chat token telegram      # or: termocode chat token discord
   ```

3. Start the bot in the project folder. Only the user ids in `--allow`
   get answers. A bot is public, so this list is required. Write
   `/whoami` to the bot to see your id.

   ```sh
   termocode chat telegram --allow 123456789
   termocode chat discord --channel 112233445566778899 --allow 998877665544332211
   ```

- Messages written while the bot was off are skipped; they do not run later.
- Someone not on the list gets one short reply with their id, and nothing else.
- `--dir`, `--model` and `--tools read|none` change the turn. Secrets are
  hidden in every answer. Discord answers never ping anyone.
- Ctrl+C stops the bot. A token the service does not take any more stops it too.

## Computer use (experimental)

The chat can look at your desktop and use it: take a screenshot, click,
type and press keys. It is off. Turn it on by hand with
`"ai_computer_use": true` in `config.json`; the AI cannot turn it on.

- Every action shows a card with the exact action ("Click left at 412,
  300", the text to type, the keys). There is no "Always allow", and
  autopilot or allow rules never skip this card.
- A screenshot is saved in `.termocode/screens/` in the project. The AI
  looks at it with `look_at`. It shows every window, so close private
  ones first.
- It needs a desktop and small helper programs: on X11 `xdotool` and
  `scrot` (or ImageMagick), on Wayland `grim` and `ydotool`, on macOS
  `cliclick` (screenshots use the built-in `screencapture`). Over SSH
  with no desktop, the tools say so.
- Only the chat in termocode has these tools. `termocode ai -x`, chat
  bots and agent CLIs do not.

## Keys at a glance

| Key | Action |
|---|---|
| `Alt+A` | Open / close the chat panel |
| `Tab` | Accept ghost text, or go to / apply the next edit |
| `Alt+\` | Suggest now |
| `Alt+|` | Toggle automatic ghost text |
| `Alt+I` | Edit selection with AI |
| `Alt+Shift+P` or `Alt+N` | Next AI profile ([AI profiles](ai-profiles.md)) |
| `Ctrl+.` | AI code actions (Explain / Fix / Edit / Doc) |

## Troubleshooting

**No ghost text appears**
:   Check that automatic suggestions are on (`Alt+|`). Check the `✦` badge in
    the status bar — if it says *AI off*, set up a provider. Local models can
    take a few seconds.

**No next edit marker appears**
:   Check that it is on (**AI: Toggle Next Edit Suggestions**). It waits for
    a short pause after an edit and shows nothing when the AI is not sure.

**`Alt+\` or `Alt+|` does nothing**
:   Your terminal may not send `Alt` keys. Use the palette:
    **AI: Trigger Inline Completion** and **AI: Toggle Inline Completions**.

**"Fix with AI" is not in the list**
:   It only shows on a line with a diagnostic. Use **Edit with AI…** instead.

**The edit was not applied**
:   The file changed after you asked. Ask again.

**Copy says "no clipboard found" or "no system clipboard"**
:   termocode found no system clipboard (the editor can still paste it). Install `wl-clipboard` (Wayland) or `xclip`
    (X11). Over SSH, use a terminal with OSC 52 (kitty, WezTerm, foot,
    Alacritty); GNOME Terminal does not support it. On Android (Termux),
    install the Termux:API app and run `pkg install termux-api`.

**The agent stopped in the middle**
:   It hit the step limit (100 by default, `ai_max_steps`). With keep going on it goes on by itself; else send "continue".
