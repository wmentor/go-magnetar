# CHANGELOG

## [1.17.0] - 2026-12-27

**Release highlights:**

- **ACP support** — go-magnetar can now run as an ACP (Agent Client Protocol) server, so you can use the agent directly from your favorite IDE (Zed, Neovim, JetBrains) via `--acp`, with session management, tool approval delegated to the client, and terminal authentication.
- **Backup/restore of settings** — added CLI logic to back up and restore your configuration.
- **Improved TUI and flows** — real-time streaming of shell command output, tab completion for `/skill`, and flow engine enhancements: `go-dev-epic` workflow, human-in-the-loop approvals via AskService, task result saving with `save_if`, and resilient execution on task errors.

### 🚀 Features

- *(guard)* Allow mktemp * with rw access mode (#849)
- *(flows)* Add go-dev-epic flow with inlined feature pipeline (#854)
- *(acp)* Add ACP protocol core and session manager (#856)
- *(cli)* Add --acp flag to launch ACP server mode (#857)
- *(cli)* Backup/restore logic (#861)
- *(acp)* Delegate command approval to the client (#862)
- *(acp)* Add structured tool lifecycle streaming with per-call attribution (#863)
- *(acp)* Sandbox agent file tools to per-session cwd (#865)
- *(acp)* Add opt-in disk persistence for session store (#866)
- *(acp)* Add session/load and shared session registry (#867)
- *(acp)* Add session lifecycle management with list, delete and titles (#868)
- *(agents)* Keep an uncompacted archival log for persistence and replay (#879)
- *(tui)* Add tab completion for /skill command (#882)
- *(exec)* Add configurable command execution timeout and SetupProcOpts to exec tool (#883)
- *(config)* Add interactive configuration wizard (#887)
- *(flows)* Route human_check approvals via AskService in ACP mode (#905)
- *(acp)* Stream nested agent events into the parent ACP session (#906)
- *(tui)* Stream shell command output in real-time (#909)
- *(flows)* Add task result saving to disk with conditional save_if support (#910)
- *(flows)* Add go-dev-epic workflow flow template to distribution (#917)

### 🐛 Bug Fixes

- *(plugins)* Validate message in agent plugin before printing raw input (#850)
- *(config)* Default ssh.user to the username string (#853)
- *(agents)* Resolve deadlock in ask loop when calling flow_* tools (#864)
- *(webfetch)* Extract result from response pointer (#873)
- *(webfetch)* Extract result from response pointer (#875)
- *(chatcmd)* Return save command messages in chat response (#874)
- *(webfetch)* Correct engine typo (#878)
- *(acp)* Replay unanswered tool calls as failed instead of completed (#880)
- *(http)* Add retry support to HTTP client factory (#881)
- *(webfetch)* Close temp file on write error (#891)
- *(agents)* Do not panic in TrimMessages on empty history (#896)
- *(codec)* Normalize MIME type case in IsBinaryFormat (#902)
- *(skill)* Propagate request context to SkillStore.List in listSkills (#900)
- *(version)* Normalize empty and (devel) build info version to devel (#899)
- *(cli)* Return an error for an unknown --profile (#893) (#904)
- *(flows)* Continue execution on task error instead of aborting (#907)
- *(tools)* Cancel GitHub follow-up requests with the caller (#912) (#913)

### 🛡️ Security

- *(guard)* Allow od as a read-only guard command (#877)
- *(acp)* Add terminal authentication support (#889)

### 📚 Documentation

- *(acp)* Expand ACP mode documentation and add example config (#858)
- *(acp)* Document ACP server mode and authentication (#914)
- *(readme)* Add ACP badge and shorten coverage label (#919)

### 🧹 Refactor

- *(acp)* Use wg.Go and SplitSeq helpers (#859)
- *(gitlab)* Write merge request fields with fmt.Fprintf (#851) (#860)
- *(cli)* Rename --configure flag to --setup (#888)
- *(acp)* Remove HTTP transport and make ACP stdio-only (#890)
- *(pptx)* Precompile and anchor slide filename regex (#901)
- *(prompts)* Improve go-scan-project prompts (#908)
- *(scripts)* Rewrite add_release_to_changelog in Go (#915)
- *(tools)* Rename system_uuid tool to uuid
- *(agents)* Prioritize direct file/exec tools over search tools (#918)

### 🎨 Styling

- *(icon)* Project svg icon (#886)

### 🧪 Testing

- *(ssh)* Remove user.Current() failure path test (#855)

### ⚙️ Miscellaneous Tasks

- Remote test_output.txt (#885)
- Add .flow in .gitignore (#911)
- *(scripts)* Add outdated dependency check

### 💼 Other

- *(deps)* Bumps github.com/sashabaranov/go-openai to v1.44.0

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/MFTTT11" data-hovercard-type="user" data-hovercard-url="/users/MFTTT11/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/MFTTT11?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@MFTTT11" title="@MFTTT11" style="border-radius: 50% !important;"></a> <a href="https://github.com/shahlal07" data-hovercard-type="user" data-hovercard-url="/users/shahlal07/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/shahlal07?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@shahlal07" title="@shahlal07" style="border-radius: 50% !important;"></a> <a href="https://github.com/noahkhomer18" data-hovercard-type="user" data-hovercard-url="/users/noahkhomer18/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/noahkhomer18?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@noahkhomer18" title="@noahkhomer18" style="border-radius: 50% !important;"></a> <a href="https://github.com/sumitkhond111-del" data-hovercard-type="user" data-hovercard-url="/users/sumitkhond111-del/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/sumitkhond111-del?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@sumitkhond111-del" title="@sumitkhond111-del" style="border-radius: 50% !important;"></a> <a href="https://github.com/Abhishek8841" data-hovercard-type="user" data-hovercard-url="/users/Abhishek8841/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Abhishek8841?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Abhishek8841" title="@Abhishek8841" style="border-radius: 50% !important;"></a> <a href="https://github.com/Eloco" data-hovercard-type="user" data-hovercard-url="/users/Eloco/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Eloco?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Eloco" title="@Eloco" style="border-radius: 50% !important;"></a> <a href="https://github.com/MeHalogen" data-hovercard-type="user" data-hovercard-url="/users/MeHalogen/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/MeHalogen?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@MeHalogen" title="@MeHalogen" style="border-radius: 50% !important;"></a> <a href="https://github.com/namanraii" data-hovercard-type="user" data-hovercard-url="/users/namanraii/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/namanraii?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@namanraii" title="@namanraii" style="border-radius: 50% !important;"></a> <a href="https://github.com/tolgacodes-dev" data-hovercard-type="user" data-hovercard-url="/users/tolgacodes-dev/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/tolgacodes-dev?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@tolgacodes-dev" title="@tolgacodes-dev" style="border-radius: 50% !important;"></a> <a href="https://github.com/viftode4" data-hovercard-type="user" data-hovercard-url="/users/viftode4/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/viftode4?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@viftode4" title="@viftode4" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.16.0] - 2026-12-21

### 🚀 Features

- *(flows)* Add human in the loop approval for transitions (#839)
- *(tui)* Preserve user feedback when flow approval is rejected (#841)

### 🐛 Bug Fixes

- *(codecs)* Avoid panic in docx codec when AddTable first row is empty (#826)
- *(markdown)* Keep multiline cells on one table row (#827)
- *(ssh)* Wrap user.Current() error when resolving the SSH user (#828)
- *(grep)* Keep the pattern and path from being parsed as options (#830)
- *(cve)* Read CVSS 3.0 scores and the modified date from NVD (#831)
- *(github)* Show PR review states as GitHub reports them (#829)
- *(web)* Ignore the query, fragment and .git suffix in github repository URLs (#832)
- *(jira)* Do not put a blank line after a nested list (#833)
- *(csv)* Read rows with a different number of fields, byte order marks and stray quotes (#834)
- *(eml)* Decode encoded headers, base64/quoted-printable bodies and charsets (#835)
- *(odt)* Keep headings, runs of spaces, tabs and line breaks (#837)
- *(excel)* Read sheets whose data starts below the first row (#836)
- *(pptx)* Read slides in numeric order (#838)
- *(agents)* Handle tool calls when finish_reason is not tool_calls (#844)

### 📚 Documentation

- *(flows)* Add flow composition documentation and update go-dev-feature config (#843)

### 🧹 Refactor

- *(tools)* Replace deprecated strings.Title in Gitlab MR fetch (#825)
- *(flows)* Rename approval fields to human_check and reject_state (#840)
- *(test)* Improve ssh test

### 🧪 Testing

- *(flows)* Add test for transition counter behavior on rejection (#842)

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/MeHalogen" data-hovercard-type="user" data-hovercard-url="/users/MeHalogen/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/MeHalogen?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@MeHalogen" title="@MeHalogen" style="border-radius: 50% !important;"></a> <a href="https://github.com/rajvveer" data-hovercard-type="user" data-hovercard-url="/users/rajvveer/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/rajvveer?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@rajvveer" title="@rajvveer" style="border-radius: 50% !important;"></a> <a href="https://github.com/aditya0si" data-hovercard-type="user" data-hovercard-url="/users/aditya0si/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/aditya0si?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@aditya0si" title="@aditya0si" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.15.0] - 2026-12-20

Release v1.15.0 is a significant milestone headlined by the **Flow Engine** — a YAML-based multi-step workflow system with stage-based task execution, dynamic task creation, result aggregation, and real-time progress tracking in the TUI. The release also brings **7zip archive support** alongside existing ZIP/TAR codecs, a new **IMAP plugin** for reading email directly from the agent, and a wave of **TUI improvements** including real-time streaming of local and SSH command output, tab completion enhancements, and cursor navigation shortcuts. On the stability front, the release includes extensive bug fixes across streaming, archive read limits (128KB cap to prevent memory exhaustion), Bearer token auth for MCP HTTP servers, expanded guard permissions, and a bump to **Go 1.27.5** — making this release a solid step toward a more capable and reliable platform.

### 🚀 Features

- *(tui)* Stream command output to the terminal in real time (#741)
- *(flows)* Add flow engine with store, plugin integration and CLI wiring (#759)
- *(flows)* Register flow plugins and support project-local flow storage (#761)
- *(archives)* Add 7zip support (#766)
- *(tui)* Add Ctrl+A and Ctrl+E cursor navigation shortcuts (#769)
- *(flows)* Show running agent name in TUI spinner (#770)
- *(flows)* Add task_create tool for dynamic task creation (#771)
- *(tui)* Ssh stream command output to terminal in real time (#773)
- *(archives)* Limit zip entry reads to 128KB (#768) (#778)
- *(flows)* Add stage-based task execution and task_results tool (#781)
- *(flows)* Add scan-aggregate sub-task creation step (#782)
- *(flows)* Scan flow per package and write aggregated report (#783)
- *(archives)* Limit 7zip entry reads to 128KB (#779) (#787)
- *(tui)* Display task progress in TUI spinner during flow execution (#793)
- *(flows)* Zero-pad generated task IDs (#801)
- *(agents)* Add hide.command option to hide agents from chat commands (#807)
- *(agents)* Add hide.tool option to suppress agent tool registration (#808)
- *(tui)* Support direct flow invocation as slash commands (#809)
- *(flows)* Add dynamically generated flow_<name> tools (#810)
- *(imap)* Add tools for reading email (#805)
- *(flows)* Add hide section to control flow visibility (#811)
- *(tui)* Add tab completion for /profile command arguments (#815)
- *(tui)* Support completion at cursor position, not just end of line (#816)
- *(tui)* Add imap plugin to enabled plugins panel (#817)
- *(flows)* Isolate Go-specific flows and include them in template delivery (#818)

### 🐛 Bug Fixes

- *(tools)* Refuse nil params in github Exec like the other Exec* methods (#717)
- *(rag)* `~` expansion in chromem data dir silently corrupts (#715) (#722)
- *(nist)* Unused error variable (#718) (#723)
- *(tools)* Jira tool redundant string(bodyBytes) conversion (#721) (#724)
- *(chatcmd)* `/write` may save a non-assistant message and does (#720) (#725)
- *(nist)* Rename url variables that shadow net/url (#719) (#726)
- *(agents)* Skip nil entries in agents Store.List() (#732)
- *(tui)* Ignore whitespace-only reasoning chunks during streaming (#742)
- *(tui)* Merge fragmented streaming blocks when content alternates (#743)
- *(tui)* Prevent streaming chunks from appending to stale blocks (#746)
- *(guard)* Fix config error (#747)
- *(skills)* Load a SKILL.md with CRLF endings or a BOM (#737)
- *(archives)* Initialize non-nil empty slice in List (#752)
- *(rag)* Remove duplicate rag_search logging in store implementations (#753)
- *(tui)* Trim trailing newline in shell output block (#757)
- *(chatcmd)* Drop the /fl alias for /flow (#764)
- *(tar)* Limit archive entry reads to 128 KiB (#776)
- *(agents)* Normalize line endings and strip BOM when parsing specs (#789)
- *(tui)* Truncate label at first newline to preserve frame border (#790)
- *(tui)* Fix command picker tab and enter behavior (#794)
- *(tools)* Confluence default negative search limit to 25 (#796)
- *(smtp)* Reject empty parsed recipient lists (#799)
- *(tools)* Fall back to os in edit when state.Root is nil (#785) (#802)
- *(web)* Cap response body size to prevent memory exhaustion (#806)
- *(ssh)* Pass the stdin parameter to the remote command (#814)

### 🛡️ Security

- *(guard)* Add sleep, which and mockery to command permissions (#744)
- *(guard)* Allow file inspection commands in guard template (#755)
- *(guard)* Allow gofmt and gofumpt with arguments (#762) (#765)
- *(guard)* Allow command -v and -V in rw mode (#772)
- *(guard)* Allow gosec as read-only command (#777)
- *(mcp)* Add Bearer token auth for HTTP servers (#791)
- *(guard)* Allow nl, true and false commands in read-only mode (#792)

### 📚 Documentation

- *(readme)* Enhance README with new sections and improve structure (#740)
- *(readme)* Add flows feature documentation (#819)

### 🧹 Refactor

- *(skills)* Replace golang.org/x/exp/maps with stdlib maps (#735)
- *(store)* Use the std maps package instead of x/exp/maps (#739)
- *(agents)* Replace golang.org/x/exp/maps with stdlib maps (#734)
- *(agents)* Narrow review agent to focused diff-based review (#745)
- *(tools)* Use bytes.NewReader for request bodies (#748) (#749)
- *(agents)* Add AgentOpts to enable task_state tool for flows (#760)
- *(flows)* Replace generic scan agents with dedicated code-scan agents (#784)

### 💼 Other

- *(deps)* Update golang.org/x/net to v0.65.0 (#767)
- *(deps)* Bump Go version to 1.27.5 (#780)
- *(agents)* Increase MaxAskLoopIteration to 100 (#756)

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/noahkhomer18" data-hovercard-type="user" data-hovercard-url="/users/noahkhomer18/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/noahkhomer18?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@noahkhomer18" title="@noahkhomer18" style="border-radius: 50% !important;"></a> <a href="https://github.com/sumitkhond111-del" data-hovercard-type="user" data-hovercard-url="/users/sumitkhond111-del/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/sumitkhond111-del?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@sumitkhond111-del" title="@sumitkhond111-del" style="border-radius: 50% !important;"></a> <a href="https://github.com/Aj242005" data-hovercard-type="user" data-hovercard-url="/users/Aj242005/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Aj242005?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Aj242005" title="@Aj242005" style="border-radius: 50% !important;"></a> <a href="https://github.com/flaviomartil" data-hovercard-type="user" data-hovercard-url="/users/flaviomartil/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/flaviomartil?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@flaviomartil" title="@flaviomartil" style="border-radius: 50% !important;"></a> <a href="https://github.com/Beehtrix" data-hovercard-type="user" data-hovercard-url="/users/Beehtrix/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Beehtrix?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Beehtrix" title="@Beehtrix" style="border-radius: 50% !important;"></a> <a href="https://github.com/SatriaBagusNurhadianto" data-hovercard-type="user" data-hovercard-url="/users/SatriaBagusNurhadianto/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/SatriaBagusNurhadianto?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@SatriaBagusNurhadianto" title="@SatriaBagusNurhadianto" style="border-radius: 50% !important;"></a> <a href="https://github.com/WTFitsmemyself" data-hovercard-type="user" data-hovercard-url="/users/WTFitsmemyself/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/WTFitsmemyself?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@WTFitsmemyself" title="@WTFitsmemyself" style="border-radius: 50% !important;"></a> <a href="https://github.com/MeHalogen" data-hovercard-type="user" data-hovercard-url="/users/MeHalogen/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/MeHalogen?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@MeHalogen" title="@MeHalogen" style="border-radius: 50% !important;"></a> <a href="https://github.com/kanalia7355" data-hovercard-type="user" data-hovercard-url="/users/kanalia7355/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/kanalia7355?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@kanalia7355" title="@kanalia7355" style="border-radius: 50% !important;"></a> <a href="https://github.com/Kadafimuamar" data-hovercard-type="user" data-hovercard-url="/users/Kadafimuamar/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Kadafimuamar?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Kadafimuamar" title="@Kadafimuamar" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.14.0] - 2026-12-13

### 🚀 Features

- *(cli)* Add -v/--version flag to show application version (#614)
- *(tui)* Add MCP servers section to plugins panel (#635)
- *(agents)* Add total generated tokens tracking and formatting (#625)
- *(tui)* Display active agent name next to spinner (#627)
- *(mcp)* Add external MCP servers support (#632)
- *(mcp)* Add example gopls configuration for MCP (#637)
- *(agents)* Add the commit-message agent to the distribution (#638)
- *(tui)* Implement paste buffer optimization for long text (#655)
- *(agents)* Add meta-creator agent (#660)
- *(printer)* Add multi-printer implementation (#663)
- *(agents)* Add explorer subagent (#682)
- *(tools)* Support Jira JQL search URLs in web_fetch processor (#684)
- *(tui)* Track and display MCP server connection status in TUI (#691)
- *(stats)* Track embedding prompt tokens in total generated tokens (#709)
- *(mcp)* Add debug option to control stdio subprocess stderr (#710)
- *(tui)* Increase paste placeholder threshold to 72 runes (#711)
- *(mcp)* Connect to MCP servers concurrently (#689)

### 🐛 Bug Fixes

- *(agents)* Handle empty requests with default prompt (#626)
- *(mcp)* Replace hardcoded MCP client version with version.GetVersion() (#640)
- *(tui)* Return /fetch usage and errors through ChatCommandResponse.Stdout (#642)
- *(tui)* Return /confluence.edit usage and errors through ChatCommandResponse (#644)
- *(tui)* Return /exec usage and block messages through ChatCommandResponse.Stdout (#646)
- *(tools)* Reject empty pattern in system_grep Exec (#648) (#651)
- *(tools)* Add nil check for params in file_list Exec (#650)
- *(agents)* Stop non-streaming model requests after cancellation (#652)
- *(tui)* Buffering mechanism for messages produced before tea.Program (#653)
- *(tui)* Improve tab expansion to preserve ANSI colors (#654)
- *(tui)* Add agent name in spinner in /continue (#656)
- *(tools)* Skip generic agent in tool and chat command registration (#657)
- *(tui)* Update /new command documentation and implementation (#658)
- *(agents)* Correct typo in gocoder agent config and add context to explorer (#659)
- *(tools)* GitHub milestone fetch max issue limit (#661)
- *(config)* Remove double ResolveEnvVars call in ProfileParamString (#671)
- *(config)* Resolve keys via calcKey in Config.Duration (#676)
- *(tools)* Encode full confluence CQL query including sort clause with url.QueryEscape (#677)
- *(security)* Reject sandbox parent path (#685)
- *(tools)* Reject an empty query and bound the websearch with its own timeout (#696) (#700)
- *(plugins)* Deep-copy Temperature in Agent.Copy (#701)
- *(nist)* Wrap rate limiter error instead of nil in NIST (#697) (#704)
- *(tools)* URL-escape GitLab branch name in ref query (#699) (#703)
- *(confluence)* Correct search API endpoint and result parsing (#705)

### 🛡️ Security

- *(deps)* Bump golang.org/x/net to v0.64.0 (#662)
- *(deps)* Bumps golang.org/x/crypto to v0.60.0 (#664)
- *(deps)* Bumps github.com/modelcontextprotocol/go-sdk to v1.9.1 (#666)
- *(access)* Add directory-based file access control (#678)
- *(access)* Replace os.Root with FileGuard interface (#679)
- *(guard)* [**breaking**] Replace LLM guard agent with pattern-based ExecGuard (#692)
- *(guard)* Support "." as alias for working directory in path config (#693)
- *(guard)* Block output redirections in readonly mode (#694)
- *(guard)* Delegate root boundary checks to FileGuard (#695)
- *(guard)* Expand command permission rules in guard plugin config (#706)

### 📚 Documentation

- *(manual)* Update Windows compatibility note in README and user manual (#624)
- *(demo)* Add general demo in README (#628)
- *(access)* Replace sandbox references with FileGuard terminology (#680)
- *(readme)* Update project description and badges in README and user manual (#708)

### 🧹 Refactor

- *(mcp)* Define MCP and MCPStorage in internal/plugin (#633)
- *(mcp)* Extract tool name generation into helper function (#634)
- *(mcp)* Add parameter value truncation for tool call logging (#636)
- *(codec)* Remove unused ErrInvalidFileFormat variable (#674)
- *(codecs)* Remove unused ErrInvalidFileFormat from keynote (#675)
- *(tools)* Rename system_date tool to date (#681)
- *(tools)* Simplify path normalization logic in file_write (#683)
- *(agents)* Add file_list and system_grep tools to meta-creator (#707)
- *(agents)* Drop AGENTS.md lookup from review agent prompt (#712)
- *(agents)* Make agent prompts project-agnostic (#713)

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/ProstoAndriuha" data-hovercard-type="user" data-hovercard-url="/users/ProstoAndriuha/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/ProstoAndriuha?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@ProstoAndriuha" title="@ProstoAndriuha" style="border-radius: 50% !important;"></a> <a href="https://github.com/hedigrrr1" data-hovercard-type="user" data-hovercard-url="/users/hedigrrr1/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/hedigrrr1?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@hedigrrr1" title="@hedigrrr1" style="border-radius: 50% !important;"></a> <a href="https://github.com/Furox-Art" data-hovercard-type="user" data-hovercard-url="/users/Furox-Art/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Furox-Art?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Furox-Art" title="@Furox-Art" style="border-radius: 50% !important;"></a> <a href="https://github.com/chenxiaokeng666-prog" data-hovercard-type="user" data-hovercard-url="/users/chenxiaokeng666-prog/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/chenxiaokeng666-prog?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@chenxiaokeng666-prog" title="@chenxiaokeng666-prog" style="border-radius: 50% !important;"></a> <a href="https://github.com/flaviomartil" data-hovercard-type="user" data-hovercard-url="/users/flaviomartil/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/flaviomartil?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@flaviomartil" title="@flaviomartil" style="border-radius: 50% !important;"></a> <a href="https://github.com/Beehtrix" data-hovercard-type="user" data-hovercard-url="/users/Beehtrix/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Beehtrix?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Beehtrix" title="@Beehtrix" style="border-radius: 50% !important;"></a> <a href="https://github.com/TheNinoDev" data-hovercard-type="user" data-hovercard-url="/users/TheNinoDev/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/TheNinoDev?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@TheNinoDev" title="@TheNinoDev" style="border-radius: 50% !important;"></a> <a href="https://github.com/noahkhomer18" data-hovercard-type="user" data-hovercard-url="/users/noahkhomer18/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/noahkhomer18?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@noahkhomer18" title="@noahkhomer18" style="border-radius: 50% !important;"></a> <a href="https://github.com/mkhlz" data-hovercard-type="user" data-hovercard-url="/users/mkhlz/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/mkhlz?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@mkhlz" title="@mkhlz" style="border-radius: 50% !important;"></a> <a href="https://github.com/litoxe" data-hovercard-type="user" data-hovercard-url="/users/litoxe/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/litoxe?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@litoxe" title="@litoxe" style="border-radius: 50% !important;"></a> <a href="https://github.com/devsoniclk" data-hovercard-type="user" data-hovercard-url="/users/devsoniclk/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/devsoniclk?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@devsoniclk" title="@devsoniclk" style="border-radius: 50% !important;"></a> <a href="https://github.com/Dani-Google" data-hovercard-type="user" data-hovercard-url="/users/Dani-Google/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Dani-Google?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Dani-Google" title="@Dani-Google" style="border-radius: 50% !important;"></a> <a href="https://github.com/Aj242005" data-hovercard-type="user" data-hovercard-url="/users/Aj242005/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Aj242005?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Aj242005" title="@Aj242005" style="border-radius: 50% !important;"></a> <a href="https://github.com/AdityaMohite47" data-hovercard-type="user" data-hovercard-url="/users/AdityaMohite47/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/AdityaMohite47?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@AdityaMohite47" title="@AdityaMohite47" style="border-radius: 50% !important;"></a> <a href="https://github.com/Abhishek8841" data-hovercard-type="user" data-hovercard-url="/users/Abhishek8841/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Abhishek8841?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Abhishek8841" title="@Abhishek8841" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.13.0] - 2026-12-06

### 🚀 Features

- *(skills)* Add coding skill with quality standards (#530)
- *(codecs)* Add TAR archive support (.tar, .tar.gz, .tgz, .tar.bz2, .tbz2) (#532)
- *(tui)* New tui design (#537)
- *(tui)* Add /clear chat command and Ctrl+L support to clean output widget (#540)
- *(tui)* Add mouse text selection with clipboard copy (#542)
- *(tui)* Add memory management for transcript blocks (#544)
- *(tui)* Add content field to sendResultMsg for agent communication (#546)
- *(tui)* Add cancel commands and requests by Esc (#547)
- *(tui)* Add read-only mode support with visual indicators (#552)
- *(tui)* Add git branch display in splash and footer (#554)
- *(agents)* Strong token usage tracking and update /stat command (#558)
- *(tui)* Add streaming support for agent responses (#561)
- *(cli)* Add --no-stream flag to disable TUI streaming (#563)
- *(cli)* Add agent selection flag (-a/--agent) (#578)
- *(tui)* Implement interactive ask mode for user input (#579)
- *(agents)* Support compaction process interrupt (#580)
- *(workflow)* Strict workflow for manager agent (#598)
- *(tui)* Add /hotkeys command for keyboard shortcuts documentation (#601)

### 🐛 Bug Fixes

- *(tools)* Count archive operations in the shared read counter (#528)
- *(rag)* Set default to chromem store when type is unset (#533) (#534)
- *(tui)* Fix linter detections (#539)
- *(tui)* Correct text selection coordinates during viewport scrolling (#543)
- *(tui)* Simplify /exec command execution output handling (#548)
- *(tui)* Ensure complete process tree cancellation for shell commands (#549)
- *(tui)* Show all enabled plugins in tab (#553)
- *(agents)* Chat agent context tool cancel (#556)
- *(agents)* Correct token usage calculation and improve compaction threshold logic (#559)
- *(tui)* Replace custom stripANSI with ansi.Strip and add expandTabs (#564)
- *(tui)* Replace sergi/go-diff with custom diff implementation (#565)
- *(tui)* Correct visualization of /read filename output (#566)
- *(tools)* Add fallback to os.ReadFile when root is nil in edit tool (#567)
- *(slack)* Handle response body read errors (#569)
- *(agents)* Add exec tool to review agent tools list (#582)
- *(tui)* Remove ambiguous /e exec short alias (#592)
- *(tools)* Send GitHub requests to github.base_url (#603)
- *(tui)* Use state.Config when available for /profile chat command (#608)
- *(tui)* Ensure cursor visibility after tab completion with long text (#609)
- *(agents)* Handle missing tool call type in streaming responses (#610)

### 🛡️ Security

- *(guard)* Restructure guard prompt for better perfomance (#560)
- *(mask)* Mask Bearer tokens (#572)
- *(mask)* Mask credentials in http(s) URLs (#571) (#573)
- *(tools)* Expand and centralize path validation logic (#599)

### 🧹 Refactor

- *(config)* Use json.MarshalIndent in DB.Save for pretty-printed sum.db (#529)
- *(config)* Remove DeliverFile function and related tests from internl/config/sum package (#531)
- *(codecs)* Remove unused variable in docx template (#536)
- *(tui)* Simplify fetch and read plugins by removing less dependency (#545)
- *(agents)* Remove unused glamour renderer (#555)
- *(agents)* Extract common agent logic into BaseAgent (#557)
- *(tools)* Remove root parameter from edit/file_list tools (#568)
- *(tools)* Remove timing CLI flag and update file write tool (#574)
- *(tools)* Remove global root state and pass root via plugin.State (#575)
- *(agents)* Remove subagents field and replace with tool-based invocation (#576)
- *(agents)* Restructure agent architecture and remove chat/subagent packages (#577)
- *(tui)* Remove /less chat command and its documentation references (#581)
- *(agents)* Simplify explorer agent instructions (#595)
- *(agents)* Remove redundant AGENTS.md instructions and add context flag (#596)

### 🎨 Styling

- *(tui)* Draw tool calls (#541)
- *(tui)* Update placeholder text to reflect expanded functionality (#605)
- *(tui)* Update project description across documentation and TUI (#607)

### 🧪 Testing

- *(guard)* Cover dangerous command patterns (#586)
- *(agents)* Add loadProjectContext unit tests (#587)
- *(tools)* Cover GitHub FetchAdvisory with mocked config and client (#594)
- *(tools)* Cover GitHub FetchRepository with mocked config and client (#597)
- *(plugins)* Add unit tests for the fetch plugin (#604)

### 💼 Other

- *(deps)* Bumps github.com/modelcontextprotocol/go-sdk to v1.9.0 (#600)
- *(deps)* Bumps github.com/wmentor/joveleaf to v1.0.1 (#606)

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/noahkhomer18" data-hovercard-type="user" data-hovercard-url="/users/noahkhomer18/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/noahkhomer18?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@noahkhomer18" title="@noahkhomer18" style="border-radius: 50% !important;"></a> <a href="https://github.com/jay23606" data-hovercard-type="user" data-hovercard-url="/users/jay23606/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/jay23606?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@jay23606" title="@jay23606" style="border-radius: 50% !important;"></a> <a href="https://github.com/Abhishek8841" data-hovercard-type="user" data-hovercard-url="/users/Abhishek8841/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Abhishek8841?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Abhishek8841" title="@Abhishek8841" style="border-radius: 50% !important;"></a> <a href="https://github.com/omarelshamy25x" data-hovercard-type="user" data-hovercard-url="/users/omarelshamy25x/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/omarelshamy25x?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@omarelshamy25x" title="@omarelshamy25x" style="border-radius: 50% !important;"></a> <a href="https://github.com/mazkev" data-hovercard-type="user" data-hovercard-url="/users/mazkev/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/mazkev?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@mazkev" title="@mazkev" style="border-radius: 50% !important;"></a> <a href="https://github.com/tonypanda7" data-hovercard-type="user" data-hovercard-url="/users/tonypanda7/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/tonypanda7?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@tonypanda7" title="@tonypanda7" style="border-radius: 50% !important;"></a> <a href="https://github.com/omkar31official-stack" data-hovercard-type="user" data-hovercard-url="/users/omkar31official-stack/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/omkar31official-stack?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@omkar31official-stack" title="@omkar31official-stack" style="border-radius: 50% !important;"></a> <a href="https://github.com/ocakciomursel-pixel" data-hovercard-type="user" data-hovercard-url="/users/ocakciomursel-pixel/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/ocakciomursel-pixel?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@ocakciomursel-pixel" title="@ocakciomursel-pixel" style="border-radius: 50% !important;"></a> <a href="https://github.com/NginxL" data-hovercard-type="user" data-hovercard-url="/users/NginxL/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/NginxL?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@NginxL" title="@NginxL" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.12.0] - 2026-11-29

### 🚀 Features

- *(config)* Autoload .env if exists in work directory (#421) (#431)
- *(codec)* Add Jupyter Notebook (.ipynb) support (#438)
- *(tools)* Add Telegram message sender tool (#450)
- *(codec)* Add Apple Keynote (.key) support (#451)
- *(chat)* Add /init chat command for project initialization (#428) (#432)
- *(chat)* Add beep notification feature for long response times (#472)
- *(agents)* Add review subagent (#473)
- *(chat)* Add direct agent invocation via chat commands (#474)
- *(agents)* Add temperature configuration support for agents (#483)
- *(archives)* Add archive plugin with file listing and reading capabilities (zip only) (#485)
- *(slack)* Add a Slack send message tool (#466)
- *(agents)* Add new agent files: gocoder.md and manager.md (#500)
- *(server)* Add HTTP server mode support (#503)
- *(server)* Add /v1/models endpoint (#514)
- *(agents)* Add doc writer agent (#516)
- *(chat)* Add /continue command for resuming conversation with last subagent (#517)
- *(agents)* Add agentic go-magnetar development flow (#518)
- *(chat)* Add /tool command to execute plugin tools with JSON params (#519)
- *(config)* Add checksum-based config file delivery (#524)

### 🐛 Bug Fixes

- *(indexer)* Report unexpected result type instead of wrapping nil error (#462)
- *(chat)* Show smtp and telegram indicators in printEnabledModules (#463)
- *(guard)* Update guard initialization in exec/ssh tools to use plugin state (#471)
- *(docs)* Fix relative file paths in documentation links (#479)
- *(mask)* Fix whitespace alignment and improve phone regex pattern (#480)
- *(agents)* Consistent response handling for both success and error cases (#481)
- *(tools)* Improve regex error handling and add ripgrep PCRE2 support (#482)
- *(agents)* Improve explorer subagent (#484)
- *(tools)* Enhance file listing with path-based glob patterns and improve directory error handling (#501)
- *(agents)* Subagents return an infinite loop error (#502)
- *(tools)* Handle empty file_read content with appropriate response (#512)
- *(agents)* Fixed the use of absolute paths in gocoder subagent (#515)

### 🛡️ Security

- *(mask)* Support IPv4/IPv6 address masking with mask.skip.ip (#382) (#433)
- *(mask)* Add AWS access key masking support (#470)
- *(mask)* Mask Slack tokens (#492)
- *(deps)* Bumps golang.org/x/crypto to v0.59.0 (#499)

### 📚 Documentation

- *(tools)* Add Slack plugin documentation (#495)
- *(tools)* Add Notifications feature to README and user manual (#523)

### 🧹 Refactor

- *(test)* Replace manual wg.Add with wg.Go in store concurrent test (#435)
- *(web)* Extract web processors to github and gitlab plugins (#437)
- *(chatcmd)* Return /compact output through ChatCommandResponse (#444)
- *(tools)* Replace string concatenation with fmt.Fprintf in confluence FetchPage (#448)
- *(agents)* Replace make-issue skill with agent (#490)
- *(tools)* Use plugin.Config in webfetch package (#498)
- *(tool)* Improve rate limiting to support tool-specific keys (#504)
- *(agents)* Centralize loop protection tool responses (#525)

### 🎨 Styling

- *(badges)* Add project badges (#452)

### 🧪 Testing

- *(tools)* Add unit tests for Jira Plugin.webFetchProc (#430)
- *(tootls)* Test cover github plugin execWebFetch skipping non-GitHub URLs (#441)
- *(tools)* Cover remaining confluence fetchPage edge cases (#443)
- *(toos)* Cover GitLab fetchGitLabMergeRequestsList (#445)
- *(tools)* Cover gitlab fetchGitLabMergeRequest web fetcher (#447)
- *(tools)* Add unit tests for telegram plugin (#454) (#457)
- *(tools)* Add unit tests for fetchGitLabFile method (#456) (#468)
- *(tools)* Add unit tests for github execWebFetch routing and error handling (#440) (#469)
- *(tools)* Add unit tests for fetchGitLabTree method (#476) (#477)
- *(plugins)* Add unit tests for internal/plugins/archive (#488)
- *(tools)* Add table-driven unit tests for fetchGitLabRepository (#489) (#494)
- *(common)* Replace hardcoded /tmp paths with t.TempDir() in tests (#505) (#510)
- *(exec)* Add platform-aware command existence checks in tests (#513)

### ⚙️ Miscellaneous Tasks

- *(lint)* Fix unused nolintlint (#493)
- *(fmt)* Code formatting (#508)

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/dianatofficial" data-hovercard-type="user" data-hovercard-url="/users/dianatofficial/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/dianatofficial?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@dianatofficial" title="@dianatofficial" style="border-radius: 50% !important;"></a> <a href="https://github.com/RiccardoBifulco" data-hovercard-type="user" data-hovercard-url="/users/RiccardoBifulco/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/RiccardoBifulco?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@RiccardoBifulco" title="@RiccardoBifulco" style="border-radius: 50% !important;"></a> <a href="https://github.com/jadhavsaurabh" data-hovercard-type="user" data-hovercard-url="/users/jadhavsaurabh/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/jadhavsaurabh?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@jadhavsaurabh" title="@jadhavsaurabh" style="border-radius: 50% !important;"></a> <a href="https://github.com/viniciusscience" data-hovercard-type="user" data-hovercard-url="/users/viniciusscience/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/viniciusscience?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@viniciusscience" title="@viniciusscience" style="border-radius: 50% !important;"></a> <a href="https://github.com/qwist1233-cpu" data-hovercard-type="user" data-hovercard-url="/users/qwist1233-cpu/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/qwist1233-cpu?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@qwist1233-cpu" title="@qwist1233-cpu" style="border-radius: 50% !important;"></a> <a href="https://github.com/isyanpcr" data-hovercard-type="user" data-hovercard-url="/users/isyanpcr/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/isyanpcr?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@isyanpcr" title="@isyanpcr" style="border-radius: 50% !important;"></a> <a href="https://github.com/harryhawwy69" data-hovercard-type="user" data-hovercard-url="/users/harryhawwy69/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/harryhawwy69?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@harryhawwy69" title="@harryhawwy69" style="border-radius: 50% !important;"></a> <a href="https://github.com/fbirds5230" data-hovercard-type="user" data-hovercard-url="/users/fbirds5230/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/fbirds5230?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@fbirds5230" title="@fbirds5230" style="border-radius: 50% !important;"></a> <a href="https://github.com/avaldivieso-meraki" data-hovercard-type="user" data-hovercard-url="/users/avaldivieso-meraki/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/avaldivieso-meraki?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@avaldivieso-meraki" title="@avaldivieso-meraki" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.11.0] - 2026-11-22

### 🚀 Features

- *(rag)* Add /rag.search chat command to test rag_search tool (#324) (#356)
- *(codecs)* Support EPUB file format for file_read tool and indexing (#24) (#364)
- *(web)* HTTP proxy support (#371)
- *(configure)* Add configurable config directory support (#377)
- *(mcp)* Added support for running go-magnetar as an MCP server (#378)
- *(mcp)* Add index tool to MCP server (#386)
- *(mcp)* Add HTTP mode support for MCP server (#387)
- *(codecs)* Add support for Apple Numbers spreadsheets (#389)
- *(tools)* Add MCP mode path restrictions for file read tool (#399)
- *(tools)* Add GHSA advisory support via cve tool (#401)
- *(cmd)* Add daemon mode support (#402)
- *(cli)* Add support for direct prompt arguments and stdin piping (#406)
- *(smtp)* Add email sending capability via SMTP plugin (#407)
- *(tools)* Add support for fetching list of GitLab merge requests (#414)
- *(tools)* Add GitHub pull requests list support (#415)
- *(tools)* Add support for fetching github open issues list (#424)
- *(mcp)* Add MCP idxtab tool (#426)

### 🐛 Bug Fixes

- *(chat)* Add validation for command name parsing (#370)
- *(chat)* Add shell command validation before execution (#376)
- *(skills)* Skip nil entries in Store.List (#394)
- *(tools)* Validate non-empty file path in github FetchFile (#395)
- *(tools)* Include offending URL in GitLab MR parse validation error (#397)
- *(skills)* Log correct error when skill frontmatter is invalid (#396)
- *(tools)* Guard the response store with an RWMutex (#423)

### 🛡️ Security

- *(mask)* Add IBAN masking support to internal/mask (#372) (#374)
- *(mcp)* Add masking service to tool result processing (#388)
- *(mask)* Add JWT token masking (#379) (#380)
- *(mask)* Mask credit card numbers (#355)

### 📚 Documentation

- *(demo)* Add RAG usage GIF to README (#369)
- *(skills)* Simplify make-issue skill instructions (#400)

### 🧹 Refactor

- *(rag)* Adjust error message formatting (#367)
- *(tools)* Remove root parameter from tool constructors (#368)
- *(http)* Move requester interfaces into the plugin package (#375)
- *(mcp)* Improve error messages for MCP server startup (#398)
- *(http)* Add new web processor infrastructure (#405)
- *(tools)* Extract confluence pages via web processor (#416)
- *(config)* Remove `include` directive and auto-load plugin configs (#417)
- *(http)* Add webFetchProc to handle JIRA URLs via web processor pipeline (#425)

### 🎨 Styling

- *(skill)* Format skill names with backticks like /tools (#365)
- *(chat)* Format agent names with backticks in /agent output (#363) (#366)

### 🧪 Testing

- *(config)* Add in-memory mock constructors and setters for Config (#42) (#357)
- *(tools)* Add unit tests for the gitlab_fetch_mr tool (#385)
- *(tools)* Add tests for GitHub issue Markdown formatting (#403)
- *(tools)* Add github format repo advisories markdown tests (#404)
- *(tools)* Cover github milestone markdown formatting (#410)
- *(config)* Add unit tests for internal/template package (#412)
- *(tools)* Add github format advisory markdown tests (#413)
- *(tools)* Add unit tests for github_repo tools (#419)


### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/dianatofficial" data-hovercard-type="user" data-hovercard-url="/users/dianatofficial/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/dianatofficial?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@dianatofficial" title="@dianatofficial" style="border-radius: 50% !important;"></a> <a href="https://github.com/RiccardoBifulco" data-hovercard-type="user" data-hovercard-url="/users/RiccardoBifulco/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/RiccardoBifulco?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@RiccardoBifulco" title="@RiccardoBifulco" style="border-radius: 50% !important;"></a> <a href="https://github.com/prascli" data-hovercard-type="user" data-hovercard-url="/users/prascli/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/prascli?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@prascli" title="@prascli" style="border-radius: 50% !important;"></a> <a href="https://github.com/bfs2021" data-hovercard-type="user" data-hovercard-url="/users/bfs2021/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/bfs2021?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@bfs2021" title="@bfs2021" style="border-radius: 50% !important;"></a> <a href="https://github.com/urumb" data-hovercard-type="user" data-hovercard-url="/users/urumb/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/urumb?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@urumb" title="@urumb" style="border-radius: 50% !important;"></a> <a href="https://github.com/tyza66" data-hovercard-type="user" data-hovercard-url="/users/tyza66/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/tyza66?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@tyza66" title="@tyza66" style="border-radius: 50% !important;"></a> <a href="https://github.com/O1sumitkumar" data-hovercard-type="user" data-hovercard-url="/users/O1sumitkumar/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/O1sumitkumar?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@O1sumitkumar" title="@O1sumitkumar" style="border-radius: 50% !important;"></a> <a href="https://github.com/marcus-beauregard" data-hovercard-type="user" data-hovercard-url="/users/marcus-beauregard/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/marcus-beauregard?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@marcus-beauregard" title="@marcus-beauregard" style="border-radius: 50% !important;"></a> <a href="https://github.com/majidninja" data-hovercard-type="user" data-hovercard-url="/users/majidninja/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/majidninja?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@majidninja" title="@majidninja" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.10.0] - 2026-11-15

### 🚀 Features

- *(tools)* Add local_changes tool for Git repository information (#309)
- *(chat)* Add /read chat command with improved file reading (#311)
- *(tools)* Add search tool for Confluence pages (#318)
- *(tools)* Add system_uuid UUID v4 tool (#313)
- *(tools)* Rate limit the system_uuid tool (#322)
- *(mask)* Support SSN masking in internal/mask package (#336)
- *(chat)* Add shell command direct execution in message input (#344)
- *(chat)* Add tab completion for chat and shell commands (#352)
- *(chat)* Add /tools command to list available tools (#339) (#353)

### 🐛 Bug Fixes

- *(tools)* File_read tool now returns pointer to tools.Response (#310)
- *(tools)* Eliminate duplicate vector store instances to fix rag_search persistence (#317)
- *(chatcmd)* Drop /r alias for /revert to avoid clash with /read (#323)
- *(codecs)* Implement rich text cell value extraction and improve hyperlink URL handling when reading .pages files (#331)
- *(codecs)* Fix fonts in DOCX files and remove invalid xml tags (#333)
- *(chat)* Add state parameter to handleCommand for response storage (#358)

### 🛡️ Security

- *(mask)* Add automatic sensitive data masking (#325)
- *(mask)* Unify token masking and add Russian document support (#330)
- *(mask)* Support phone number masking with skip configuration (#329) (#354)

### 📚 Documentation

- *(mask)* Update documentation to reflect extended coverage (#341)
- *(common)* Update readme and add project logo (#360)

### 🧹 Refactor

- *(tools)* Rename file_edit tools to edit and remove file_edit_multiple (#308)
- *(indexer)* Use file_read tool for file content extraction (#319)
- *(agents)* Optimize tool rate limit checking in agents loop (#326)
- *(mask)* Remove standalone SSN function and simplify test (#340)
- *(http)* Pass config to http client factory constructor (#343)
- *(tools)* Format tool names in /tools chat command (#359)

### 🎨 Styling

- *(linter)* Enable noctx linter (#307)
- *(common)* Bumps golangci-lint to v2.15.0 (#332)

### 🧪 Testing

- *(tools)* Add comprehensive test suite for gitlab file fetching (#315)
- *(tools)* Add unit tests for jira task search functionality (#316)
- *(tools)* Add unit tests for jira_task_get tool (#320)
- *(tools)* Add unit tests for jira create task functionality (#327)
- *(tools)* Gitlab tree rewrite tests with table-driven approach (#328)
- *(tools)* Cover confluence FetchPage scenarios (#337)
- *(common)* Remove unnecessary variable shadowing in test (#342)
- *(tools)* Add unit tests for web search functionality (#351)

### ⚙️ Miscellaneous Tasks

- *(dependencies)* Bumps github.com/sashabaranov/go-openai from v1.42.1 to v1.43.0 (#314)
- *(build)* Update Go version to 1.27.4 (#348)
- *(build)* Bumps external dependencies (#350)

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/dianatofficial" data-hovercard-type="user" data-hovercard-url="/users/dianatofficial/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/dianatofficial?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@dianatofficial" title="@dianatofficial" style="border-radius: 50% !important;"></a> <a href="https://github.com/Abhishek8841" data-hovercard-type="user" data-hovercard-url="/users/Abhishek8841/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Abhishek8841?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Abhishek8841" title="@Abhishek8841" style="border-radius: 50% !important;"></a> <a href="https://github.com/shubhambaghel34" data-hovercard-type="user" data-hovercard-url="/users/shubhambaghel34/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/shubhambaghel34?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@shubhambaghel34" title="@shubhambaghel34" style="border-radius: 50% !important;"></a> <a href="https://github.com/shounakjoshi88-a11y" data-hovercard-type="user" data-hovercard-url="/users/shounakjoshi88-a11y/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/shounakjoshi88-a11y?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@shounakjoshi88-a11y" title="@shounakjoshi88-a11y" style="border-radius: 50% !important;"></a> <a href="https://github.com/indraoverflow" data-hovercard-type="user" data-hovercard-url="/users/indraoverflow/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/indraoverflow?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@indraoverflow" title="@indraoverflow" style="border-radius: 50% !important;"></a> <a href="https://github.com/har5h1tha" data-hovercard-type="user" data-hovercard-url="/users/har5h1tha/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/har5h1tha?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@har5h1tha" title="@har5h1tha" style="border-radius: 50% !important;"></a> <a href="https://github.com/chiragjangiir" data-hovercard-type="user" data-hovercard-url="/users/chiragjangiir/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/chiragjangiir?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@chiragjangiir" title="@chiragjangiir" style="border-radius: 50% !important;"></a>
</div><br/><br/>

## [1.9.0] - 2026-11-08

### 🚀 Features

- *(codecs)* Add Apple Pages document support (#300)
- *(tools)* Add docx write support to file_write tool (#265)
- *(indexer)* Index directories recursively with /index -r command (#244)
- *(agents)* Added subagents system (#279)
- *(chat)* Return list enabled agents when /agent has no arguments (#283)
- *(agents)* Implement synchronous agent execution mode (#287)
- *(config)* Add environment variable to config parameter mapping (#290)
- *(agents)* Add profile support for agents (#294)
- *(agents)* Agent-specific tools (#295)
- *(stat)* Add statistics tracking for file operations (chat command /stat) (#299)
- *(chat)* Add "Good bye!" message to exit command response (#259)

### 🐛 Bug Fixes

- *(chat)* Panic /confluence.edit chat command (#264)
- *(config)* Fix environment variable mapping for fields with underscores (#292)

### 🛡️ Security

- *(codecs)* Add path traversal protection for file write codec (#271)
- *(dependencies)* Bumps github.com/xuri/excelize/v2 to v2.11.1 (fixed GO-2026-6684, GO-2026-6685, GO-2026-6688, GO-2026-6689) (#272)
- *(agents)* Add directory access restrictions and improve security constraints (#293)
- *(guard)* Block GitHub and GitLab CLI commands (#297)

### 📚 Documentation

- *(tools)* Update file_write tool description (#261)
- *(codecs)* Update file formats table with read/write support status (#270)
- *(common)* Added CODE_OF_CONDUCT.md (#277)
- *(agents)* Add documentation for subagents feature (#288)
- *(common)* Update architecture.md with new interfaces and components (#301)

### 🧹 Refactor

- *(agents)* Improve agent tool logging and output formatting (#289)

### 🎨 Styling

- *(icons)* Replace generic tool icon with context-specific icons (#298)

### 🧪 Testing

- *(plugins)* Add unit tests for GitHub plugin (#268)
- *(plugins)* Add confluence plugin unit tests (#269)
- *(plugins)* Add unit tests for file plugin initialization and registration (#274)
- *(tools)* Add comprehensive unit tests for github formatTreeMarkdown (#278)
- *(plugins)* Add unit tests for jira plugin (#286)
- *(plugins)* Added rag plugin unit tests (#291)
- *(plugins)* Fix rag plugin test (#296)
- *(plugins)* Add gitlab plugin unit tests (#302)
- *(plugins)* Add unit tests for CVE plugin (#303)
- *(plugins)* Add plugin unit test for /new chat command (#304)

### ⚙️ Miscellaneous Tasks

- *(utils)* Add .rgignore to ignore generated go files in testdata directories (#276)

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/sshnox" data-hovercard-type="user" data-hovercard-url="/users/sshnox/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/sshnox?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@sshnox" title="@sshnox" style="border-radius: 50% !important;"></a> <a href="https://github.com/spayder" data-hovercard-type="user" data-hovercard-url="/users/spayder/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/spayder?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@spayder" title="@spayder" style="border-radius: 50% !important;"></a> <a href="https://github.com/Abhishek8841" data-hovercard-type="user" data-hovercard-url="/users/Abhishek8841/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Abhishek8841?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Abhishek8841" title="@Abhishek8841" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.8.0] - 2026-11-01

### 🚀 Features

- *(search)* Add ripgrep (rg) support as preferred search tool if available
- *(codec)* Add EML file support
- *(summarizer)* Support configurable compact.mode strategy (#216)
- *(security)* Add NIST adapter support for CVE identifiers (#220)
- *(security)* Add rd, rmdir, reboot, shutdown, del, assoc to command blocklists (#207)
- *(web)* Add rate limiting for NIST and web search APIs (#242)
- *(stat)* Add HTTP request metrics (#250)

### 🐛 Bug Fixes

- *(cve)* Cover nil and markdown formatting (#208)
- *(web)* Remove stray fmt.Println on MIME codec decode error (#213)
- *(web)* Add https to scheme-less URLs (#224)
- *(chat)* Prevent infinite loop by truncating message history (#243)
- *(skills)* Enhance commit-message skill instructions (#241)

### 📚 Documentation

- *(docs)* Update README with new features and tool documentation (#218)

### 🧹 Refactor

- *(security)* Move security patterns to interceptor package
- *(rag)* Centralize embedding client initialization (#215)
- *(tools)* Introduce unified tool architecture with plugin registration (#217)
- *(tools)* Reorganize web tools into separate packages
- *(tools)* Split monolithic Jira tools into separate tool types (#225)
- *(tools)* Extract tools and remove ConfluenceTools legacy code (#226)
- *(tools)* Split GitLab tools into separate packages and support new architecture (#227)
- *(tools)* Migrate github tools to tool store API (#228)
- *(tools)* Replace RAGTools with Tool interface for rag_search (#239)
- *(tools)* Refactor last_response plugin (#240)
- *(tools)* Remove legacy string APIs from websearch (#246)
- *(tools)* Remove deprecated file_edit tool schema functions (#247)
- *(tools)* Remove unused OpenAI tool definitions in github tools (#248)
- *(agent)* Simplify tool execution logic and remove old LLMTool abstraction (#249)
- *(tools)* Remove IsSearchTool flag from tool structure (#252)
- *(tools)* Remove static tool definitions from confluence and web packages (#253)

### 🧪 Testing

- *(generic)* Add unit tests for FileList method (#214)
- *(web)* Update tests to use new web tool structure
- *(web)* Avoid assuming tool map order (#223)

### 💼 Other

- *(security)* Bumps Go version to 1.27.3 (#229)
- *(security)* Update dependencies (#230)

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/duongynhi000005-oss" data-hovercard-type="user" data-hovercard-url="/users/duongynhi000005-oss/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/duongynhi000005-oss?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@duongynhi000005-oss" title="@duongynhi000005-oss" style="border-radius: 50% !important;"></a> <a href="https://github.com/Vamsi-2581" data-hovercard-type="user" data-hovercard-url="/users/Vamsi-2581/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Vamsi-2581?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Vamsi-2581" title="@Vamsi-2581" style="border-radius: 50% !important;"></a> <a href="https://github.com/udayx-dev" data-hovercard-type="user" data-hovercard-url="/users/udayx-dev/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/udayx-dev?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@udayx-dev" title="@udayx-dev" style="border-radius: 50% !important;"></a> <a href="https://github.com/SatriaBagusNurhadianto" data-hovercard-type="user" data-hovercard-url="/users/SatriaBagusNurhadianto/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/SatriaBagusNurhadianto?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@SatriaBagusNurhadianto" title="@SatriaBagusNurhadianto" style="border-radius: 50% !important;"></a> <a href="https://github.com/dannyward630" data-hovercard-type="user" data-hovercard-url="/users/dannyward630/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/dannyward630?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@dannyward630" title="@dannyward630" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.7.0] - 2026-10-25

### 🚀 Features

- *(chat)* Fallback to CLAUDE.md when AGENTS.md is not found
- *(tools)* Add file_edit and file_edit_multiple tools
- *(chat)* Add /exec command for shell command execution
- *(tools)* Drop unused tool file_exists
- *(chat)* Add /revert command to undo last conversation turn
- *(tools)* Add last_response tool
- *(github)* Add support for fetching GitHub releases
- *(chat)* Command /copy now supports both LLM responses and chat command results
- *(guard)* Add allow utilities configuration for security checks
- *(chat)* Add /timing and --enable-timing to show execution time
- *(cli)* Add --skill flag to apply skills at startup
- *(tools)* Replace unified search tool with independent web_search and rag_search tools
- *(tools)* Add transparent gzip decompression to file_read
- *(web)* Add web.disable.fetch and web.disable.search settings
- *(confluence)* Add support for Confluence macros and fix HTML handling

### 🐛 Bug Fixes

- *(help)* Return markdown through command output
- *(chat)* Render command /profile output as markdown
- *(tools)* Register system_date without requiring the date utility
- *(build)* Correct gofmpt to gofumpt typo in Makefile
- *(tools)* Validate file size before reading contents
- *(config)* Update the profile key in SetProfile
- *(printer)* Make the printer and the default printer safe for concurrent use
- *(tools)* Added text about gzip support in file_read tool description
- *(chat)* Return /readonly command output in chat response
- *(network)* Fix OpenAI client memory leaks
- *(chat)* Write returns diagnostics as markdown in ChatCommandResponse.Stdout, with tests

### 📚 Documentation

- Added CONTRIBUTING.md
- Added faq.md

### 🚜 Refactor

- Add NoLog flag to ChatCommandResponse
- *(tools)* Add output showing what file_edit changed
- *(chat)* Command /stat outputs a Markdown table
- Flexible types for tool calls
- New tools storage prototype

### 💼 Other

- *(release)* Constrain GoReleaser to v2

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor" data-hovercard-type="user" data-hovercard-url="/users/wmentor/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@wmentor" title="@wmentor" style="border-radius: 50% !important;"></a> <a href="https://github.com/bercedev" data-hovercard-type="user" data-hovercard-url="/users/bercedev/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/bercedev?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@bercedev" title="@bercedev" style="border-radius: 50% !important;"></a> <a href="https://github.com/Abhishek8841" data-hovercard-type="user" data-hovercard-url="/users/Abhishek8841/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Abhishek8841?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Abhishek8841" title="@Abhishek8841" style="border-radius: 50% !important;"></a> <a href="https://github.com/yuefdev" data-hovercard-type="user" data-hovercard-url="/users/yuefdev/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/yuefdev?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@yuefdev" title="@yuefdev" style="border-radius: 50% !important;"></a> <a href="https://github.com/rootsiemen" data-hovercard-type="user" data-hovercard-url="/users/rootsiemen/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/rootsiemen?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@rootsiemen" title="@rootsiemen" style="border-radius: 50% !important;"></a> <a href="https://github.com/montionugera" data-hovercard-type="user" data-hovercard-url="/users/montionugera/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/montionugera?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@montionugera" title="@montionugera" style="border-radius: 50% !important;"></a> <a href="https://github.com/masyarakatai" data-hovercard-type="user" data-hovercard-url="/users/masyarakatai/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/masyarakatai?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@masyarakatai" title="@masyarakatai" style="border-radius: 50% !important;"></a> <a href="https://github.com/LetMeSleep8h" data-hovercard-type="user" data-hovercard-url="/users/LetMeSleep8h/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/LetMeSleep8h?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@LetMeSleep8h" title="@LetMeSleep8h" style="border-radius: 50% !important;"></a> <a href="https://github.com/Jah-yee" data-hovercard-type="user" data-hovercard-url="/users/Jah-yee/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Jah-yee?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Jah-yee" title="@Jah-yee" style="border-radius: 50% !important;"></a> <a href="https://github.com/Doomguy-BFG9000" data-hovercard-type="user" data-hovercard-url="/users/Doomguy-BFG9000/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/Doomguy-BFG9000?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@Doomguy-BFG9000" title="@Doomguy-BFG9000" style="border-radius: 50% !important;"></a> <a href="https://github.com/bxanedot" data-hovercard-type="user" data-hovercard-url="/users/bxanedot/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/bxanedot?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@bxanedot" title="@bxanedot" style="border-radius: 50% !important;"></a> <a href="https://github.com/abdulmuhaimin-abualuruq" data-hovercard-type="user" data-hovercard-url="/users/abdulmuhaimin-abualuruq/hovercard" data-octo-click="hovercard-link-click" data-octo-dimensions="link_type:self" aria-keyshortcuts="Alt+ArrowUp"><img src="https://avatars.githubusercontent.com/abdulmuhaimin-abualuruq?v=4&s=64" width="32" height="32" data-view-component="true" class="avatar-user" alt="@abdulmuhaimin-abualuruq" title="@abdulmuhaimin-abualuruq" style="border-radius: 50% !important;"></a> 
</div><br/><br/>

## [1.6.0] - 2026-10-18

### 🚀 Features

- *(cli)* Support `-` as stdin input for --file / -f flag
- *(codec)* Add MIME type support for web fetch and document decoding
- *(chat)* Allow /copy [index] to select a prior assistant answer
- *(skill)* Add commit-message skill
- *(jira)* Add Jira issue creation capability
- *(gitlab)* Add support for GitLab repositories, files, and tree structures
- *(skill)* Add bug-hunter skill for detecting common bugs
- *(confluence)* Add support for tables in posts
- *(github)* Add support for fetching GitHub pull requests

### 🐛 Bug Fixes

- *(confluence)* Properly escape horizontal rules in Markdown-to-HTML conversion
- *(confluence)* Decode short page IDs with URL-safe characters
- *(web)* Extract short GitLab /-/mr/ merge request URLs
- *(tools)* Stop replaceAllPatterns from looping on unchanged placeholders
- *(jira)* Add unit tests and fix HTML conversion regex patterns

### 🚜 Refactor

- *(chat)* Introduce ChatCommandInput struct for command execution
- *(printer)* Convert Printer to interface and add ConsolePrinter implementation
- *(tools)* Use time package in SystemDate instead of the date command
- *(build)* Reorganize Makefile targets and improve code formatting
- *(chat)* Centralize answer printing and add stdout support

### 🧪 Testing

- *(web)* Cover and simplify JIRA URL extraction
- *(tools)* Add unit tests for processFiles
- *(tools)* Cover unreadable files and empty names in processFiles

### ⚙️ Miscellaneous Tasks

- *(build)* Bumps mockery to v3.8.1
- *(release)* Use archives.formats for GoReleaser v2
- *(skill)* Improve make-issue skill instructions
- *(ci)* Add lefthook to dev tools setup
- *(ci)* Enable errorlint and use errors.Is for io.EOF checks
- *(skill)* Add code style and unit testing guidelines to AGENTS.md
- *(release)* Append contributor list with avatars to CHANGELOG.md

### 👥 Contributors

<div align="left" style="padding-left: 20px;">
<a href="https://github.com/wmentor"><img src="https://avatars.githubusercontent.com/wmentor?v=4&s=64" width="32" height="32" alt="@wmentor" title="@wmentor" style="border-radius:50%"></a> <a href="https://github.com/spayder"><img src="https://avatars.githubusercontent.com/spayder?v=4&s=64" width="32" height="32" alt="@spayder" title="@spayder" style="border-radius:50%"></a> <a href="https://github.com/Detoy"><img src="https://avatars.githubusercontent.com/Detoy?v=4&s=64" width="32" height="32" alt="@Detoy" title="@Detoy" style="border-radius:50%"></a> <a href="https://github.com/pollychen-lab"><img src="https://avatars.githubusercontent.com/pollychen-lab?v=4&s=64" width="32" height="32" alt="@pollychen-lab" title="@pollychen-lab" style="border-radius:50%"></a> <a href="https://github.com/himanshu748"><img src="https://avatars.githubusercontent.com/himanshu748?v=4&s=64" width="32" height="32" alt="@himanshu748" title="@himanshu748" style="border-radius:50%"></a> 
</div><br/><br/>

## [1.5.0] - 2026-10-11

### 🚀 Features

- Chat command /idxtab now supports configuration filenames starting with tilde
- Add Chromem vector store as default for RAG
- Add unified search tool that combines WEB and RAG search
- Implementation skills storage, loading skill logic and /skill chat command

### 🐛 Bug Fixes

- Expand ~ in /fetch output filename
- *(confluence_page_edit)* Correct HTML body generation
- Invert ssh.enable check in SSHExec
- Show ssh and guard in enabled plugins on startup

### 📚 Documentation

- Add Data Residency documentation

### 🚜 Refactor

- *(rag)* Restructure architecture with interface-based design
- Changed ChatCommand.Execute to return response object

### 💼 Other

- Update Go version to 1.27.2
## [1.4.0] - 2026-10-02

### 🚀 Features

- Add Confluence page editing support via /confluence.edit command and confluence_page_edit tool
- Add confluence.readonly config parameter for disabling page editing
- Add --read-only CLI flag to active read-only mode
- Add RSS feed support to web_fetch tool

### 🚜 Refactor

- Extract Confluence tools to dedicated package

### ⚙️ Miscellaneous Tasks

- Add golangci-lint configuration and code refactor
- Added pull request flow
## [1.3.0] - 2026-09-26

### 🚀 Features

- Add /profile chat command for profile switching
- Add full HTML support across all tools (file_read, indexing, web_fetch)
- Web_search tool integration

### 🐛 Bug Fixes

- *(profile)* Reconfigure OpenAI client when switching profiles (#47)
- Fix release script

### ⚙️ Miscellaneous Tasks

- *(templates)* Bug and feature request templates
- Fix changelog script

### 💼 Other

- *(release)* Using git cliff to generate CHANGELOG.md and a release page
- *(release)* Build release script
## [1.2.0] - 2026-09-21

### 🚀 Features

- Add clipboard copy command and refactor plugin system (#34)
- Add config versioning, include directive support, fix rag indexer, change config location (#37)

### 💼 Other

- Bump external dependencies
## [1.1.0] - 2026-09-18

### 🚀 Features

- Add CSV and XLSX file support
- Add SSH tool with optional user and dir parameters
- Add TSV file support in file reading

### 🚜 Refactor

- Disable external integrations by default in config

### 💼 Other

- Integrating a build project via goreleaser when submitting a tag (#30)
## [1.0.0] - 2026-09-13

### 🚀 Features

- Add -p/--profile flag to override configuration profile
- *(config)* Add $file:filename support for file content substitution
- Add GitHub Issues support to web_fetch and github_repo tool
- Add GitHub Milestones support to web_fetch and github_milestone tool
- Add .pptx support via internal/common package
- Add environment variable support to text preprocessor
- *(github)* Add security advisory support
- Add CVE lookup tool and update agent tools documentation
- Add session loading support and refactor chat commands documentation

### 🐛 Bug Fixes

- Potential infinite loop

### 🚜 Refactor

- Replace strings.Builder.WriteString with fmt.Fprintf for better efficiency
- Categorize tools as search vs lookup and improve loop protection
