# Security Policy

go-magnetar is a local AI agent that reads untrusted content (web pages, documents,
Confluence/JIRA/GitHub/GitLab data), executes shell commands, and stores credentials
for external systems. Vulnerabilities in its safety boundaries are taken seriously.
This document describes what is in scope, how to report, and what to expect.

## Supported Versions

Security fixes are provided only for the latest stable release line.
Please reproduce on the latest release before reporting.

| Version | Supported |
| ------- | --------- |
| 1.17.x  | ✅ Yes    |
| < 1.17  | ❌ No — upgrade to the latest release |

Critical issues may trigger an out-of-band patch release (e.g. `v1.17.1`).
Other fixes ship with the regular release cadence.

## Reporting a Vulnerability

**Do not open public issues, pull requests, or discussions for vulnerabilities.**

1. **Preferred:** GitHub Private Vulnerability Reporting —
   [Report a vulnerability](https://github.com/wmentor/go-magnetar/security/advisories/new)
   (Security → Advisories → "Report a vulnerability"). This creates a private
   channel visible only to the maintainers.
2. **Fallback:** email **mikkirillov@yandex.ru** with subject
   `[SECURITY] go-magnetar: <short summary>`.

Reports in **English or Russian** are both welcome.

Please include:

- go-magnetar version (`go-magnetar -v`), OS/arch, installation method;
- relevant configuration **with all secrets redacted** (profile, `guard.exec`
  rules, read-only state, enabled plugins/integrations, MCP/ACP mode);
- minimal reproduction steps or a proof of concept;
- impact: what boundary is crossed (command execution, file write, secret
  disclosure, etc.) and under which preconditions;
- logs or transcripts **with secrets and personal data removed**;
- optional: suggested fix.

Please report one vulnerability per report, and avoid testing against systems
or data you do not own.

## What to Expect

This is a maintainer-driven project; the following are best-effort targets,
not contractual SLAs:

| Stage                          | Target |
| ------------------------------ | ------ |
| Acknowledgement of your report | within 72 hours |
| Triage and severity assessment | within 7 days |
| Fix for Critical severity      | patch release ASAP, target ≤ 7 days |
| Fix for High severity          | target ≤ 14 days (usually next release) |
| Fix for Medium/Low severity    | scheduled into an upcoming release |

We follow **coordinated disclosure**:

- fixes are developed privately and released together with a GitHub Security
  Advisory; a CVE is requested via GitHub when appropriate;
- default disclosure window: upon fix release, or **90 days** after the report
  at the latest, unless an extension is mutually agreed;
- reporters are credited in the advisory and release notes unless anonymity
  is requested.

There is **no paid bug bounty program**. We are happy to credit researchers
and will not pursue legal action against good-faith research (see Safe Harbor).

## Scope

Examples of in-scope issues (non-exhaustive):

- **Guard bypass:** execution of commands blocked by `guard.exec` rules, or
  writes/command execution while `--read-only` / `/readonly` is active.
- **Secret handling:** bypass of env stripping (`TOKEN`, `KEY`, `SECRET`,
  `PASS`, …), bypass of sensitive-data masking, secrets leaking into logs,
  session files (`/session.save`), history, RAG store, or tool output.
- **File codecs & archives:** path traversal on extraction (ZIP/TAR/7z slip),
  symlink attacks, panics, zip bombs or unbounded resource consumption when
  reading/parsing documents (`.pdf`, `.docx`, `.xlsx`, `.epub`, `.ipynb`, …).
- **File tools:** path traversal or writes outside the working directory via
  `file_read` / `file_write` / `edit` / `file_list`.
- **`web_fetch` / integrations:** SSRF to internal or link-local addresses
  (e.g. cloud metadata endpoints), scheme smuggling (`file://`, …),
  credential leakage to non-matching hosts, token forwarding on redirects.
- **MCP server mode (`--mcp`, `--daemon`):** unauthenticated access to exposed
  tools, tool exposure beyond the configured set, request forgery against the
  HTTP daemon, binding/exposure issues.
- **ACP mode (`--acp`):** bypass of client-side tool approval delegation or
  session isolation.
- **Prompt-injection → enforcement bypass:** untrusted content (web pages,
  indexed documents, issue/page text from integrations, project-level
  `AGENTS.md`/skills from a cloned repository) causing tool calls that the
  documented enforcement layer (guard, read-only, approvals) should have
  blocked.
- **SSH tool:** credential or host-key verification weaknesses.
- **Config backup/restore:** path traversal or code execution via
  `--backup` / `--restore` archives.
- **Release artifacts:** checksum/signature verification weaknesses.

## Out of Scope

- Model behavior without a bypassed technical control: jailbreaks, harmful or
  incorrect model output, hallucinations. Report these to the model provider.
- Attacks that require the attacker to already control your configuration,
  binary, machine, or LLM endpoint (these are trusted inputs by design).
- Findings on unsupported versions, or against third-party services
  themselves (LLM APIs, Confluence/JIRA/GitLab servers).
- Resource exhaustion requiring unreasonable configuration or input sizes
  beyond documented limits; rate limits of external APIs.
- Social engineering, physical attacks, or issues in WSL/Cygwin layers on
  Windows (go-magnetar targets Unix-like environments).
- Scanner output without a working proof of concept and demonstrated impact.

## Trust Model (brief)

To help triage, the intended boundaries are:

- **Trusted:** user input, `~/.go-magnetar/` configuration and credentials,
  explicitly enabled plugins, the configured LLM endpoint.
- **Untrusted:** web content, fetched/indexed documents, remote integration
  content, files in repositories you open. Untrusted content must never be
  able to cross enforcement boundaries (guard, read-only, approvals).
- `guard.exec` pattern rules and secret masking are **defense-in-depth**, not
  an OS sandbox. For hostile workloads, combine read-only mode, least-privilege
  tokens, and OS-level isolation. See [docs/security.md](docs/security.md)
  for the full security model and hardening guidance.

## Safe Harbor

We support good-faith security research. If you:

- make a good-faith effort to avoid privacy violations, data destruction, and
  service disruption;
- test only against your own instances, accounts, and data;
- do not exfiltrate, modify, or retain other users' data;
- give us a reasonable time to fix before public disclosure;

we will not initiate or support legal action against you for your research,
and we will work with you to understand and resolve the issue quickly.

## References

- Security model & hardening: [docs/security.md](docs/security.md)
- Data residency: [docs/data_residency.md](docs/data_residency.md)
- Configuration reference: [docs/configuration.md](docs/configuration.md)
