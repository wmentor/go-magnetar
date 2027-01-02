# Skills

Skills provide specialized instructions and workflows for specific tasks. go-magnetar loads skills from six directories, lowest priority first:

1. `~/.claude/skills`: Claude Code user skills
2. `~/.agents/skills`: Agents framework user skills
3. `~/.go-magnetar/skills`: go-magnetar user skills
4. `{current_dir}/.claude/skills`: Claude Code project skills
5. `{current_dir}/.agents/skills`: Agents framework project skills
6. `{current_dir}/.go-magnetar/skills`: go-magnetar project skills

If several directories have a skill with the same name, the one with the highest priority is used. So project skills have priority over user skills. Directories that don't exist are skipped.

## Skill Format

Each skill is stored in a directory containing a `SKILL.md` file with the following structure:

**IMPORTANT LIMITATION (Current Version):**
- Skills currently only support the `SKILL.md` file
- Supporting files and scripts are not yet loaded or executed
- If a skill directory contains additional files (e.g., scripts, templates, data files), they are ignored
- This is a known limitation and support for additional files will be added in future releases

```markdown
my-skill/
├── SKILL.md           ← Only supported file currently
└── auxiliary.txt      ← Currently ignored (will be supported in future)
```

```markdown
---
name: skill-name
description: Skill description
disable: false
---
Skill content goes here...
```

### Fields

| Field | Type | Required | Description |
|---|---|---|---|
| `name` | string | Yes | Unique skill identifier |
| `description` | string | Yes | Brief description of what the skill does |
| `disable` | boolean | No | Set to `true` to disable the skill (default: `false`) |

### Runtime Fields

The following fields are set automatically when skills are loaded and are not user-configurable:

| Field | Type | Description |
|---|---|---|
| `location` | string | Absolute path to the directory containing the `SKILL.md` file |

The `location` field is useful for future features that may need to reference files relative to the skill directory (e.g., templates, scripts, or auxiliary data files).

## Skill Content Structure

The skill content is divided into several sections:

### Fields Section
The YAML frontmatter at the top of the file defines skill metadata:

```markdown
---
name: skill-name
description: Skill description
disable: false
---
```

### Main Instructions
The primary instructions for the skill, explaining what the skill does and how to use it.

### Important Rules
Mandatory rules that must be followed. Use bold formatting for emphasis:
- **YOU ARE PROHIBITED FROM** ...
- **YOU MUST** ...

### Critical Restrictions
Actions that are strictly forbidden:
- **YOU ARE PROHIBITED FROM MODIFYING ANY FILES** in the project directory
- Your only responsibility is to formulate the issue content in Markdown format
- Do not run any commands that would modify the filesystem

### Prohibited Tools
Skills can specify which tools are forbidden to use:
- FORBIDDEN from using the *search* tool
- FORBIDDEN from using any GitHub-related tools (e.g., github_*)

### Templates
Skills can provide templates to guide output format:
- Bug Report Template
- Feature Request Template

### Output Format
Specifies the exact format requirements for the skill output:
- Begin with the appropriate headers
- Use proper Markdown formatting throughout
- Include code blocks for YAML, JSON, or logs
- **ALL ISSUES MUST START WITH "Task: <title issue>" PREFIX**

### Workflow
Step-by-step instructions for the skill execution:
1. Read the user's request carefully
2. If details are unclear, ask specific questions to clarify before finalizing
3. Determine whether it's a bug or feature request
4. Apply the appropriate template structure
5. Fill in all relevant sections with detailed information
6. Review for completeness and clarity
7. Output the final Markdown issue

## Examples

### Basic Skill

```
my-skill/
└── SKILL.md
```

```markdown
---
name: go-module-help
description: Helper for Go module operations
disable: false
---
When working with Go modules, always run `go mod tidy` after adding or removing imports...
```

### Disabled Skill

```markdown
---
name: legacy-workflow
description: Old workflow instructions
disable: true
---
These instructions are outdated and should not be used...
```

## Directory Structure

All six directories have the same structure. Hidden directories (starting with `.`) inside them are skipped, and symbolic links to directories are not followed.

```
~/.go-magnetar/skills/
└── go-mod/
    └── SKILL.md
└── docker-help/
    └── SKILL.md

project/.go-magnetar/skills/
└── project-specific/
    └── SKILL.md
```

## Skill Priority and Conflict Resolution

When skills with the same name exist in multiple locations, **project skills always take precedence over user skills**.

### Conflict Resolution Rules

1. **Project skills have absolute priority** — if a skill exists in one of the project directories, it will be used regardless of whether the same skill exists in a user directory. On the same level, `.go-magnetar/skills` has priority over `.agents/skills`, and `.agents/skills` over `.claude/skills`.

2. **User skills serve as fallback** — if a skill is not found in the project directories, the system falls back to user-level skills

3. **No merging occurs** — when a conflict arises, the entire skill with the higher priority replaces the other one; partial merges or combinations are not supported

4. **Explicit disabling override** — a project skill can disable a user skill by setting `disable: true` in its frontmatter, effectively making the skill unavailable even if the user skill is enabled

This priority system ensures that project-specific skills always override general-purpose user skills, providing a clean way to customize behavior per project while maintaining user-level defaults.

## Using Skills

Skills can be activated in two ways: via the `/skill` command or via individual skill commands.

### List Available Skills

```
> /skill
Available skills:
  * `coding` - Programming and code assistance
  * `writing` - Writing and content creation
```

### Using the `/skill` Command

The `/skill` command (alias: `/sk`) is the traditional way to activate skills:

```
> /skill coding
Loaded skill: coding
```

Load a skill with context:

```
> /skill writing "Help me write a blog post"
Loaded skill: writing
```

### Using Individual Skill Commands

Each enabled skill is automatically registered as its own chat command. This provides a more direct way to invoke skills:

```
> /coding Write a function to sort a slice
Loaded skill: coding
```

```
> /writing Help me write a blog post
Loaded skill: writing
```

Individual skill commands:
- Are named after the skill (e.g., skill `coding` → `/coding` command)
- Only register for enabled skills (disabled skills are skipped)
- Accept an optional message argument, just like `/skill <name> <message>`
- Appear in the `/help` listing with the skill's description

This pattern matches how agents work — just as you can run `/agent coding` or simply `/coding`, you can now run `/skill coding` or simply `/coding`.

### How Skill Content Is Applied

When a skill is loaded, the `/skill` command injects three synthetic messages into the conversation history to simulate the LLM having called the `skill` tool itself:

1. **User message** — either the user's optional text, or a default instruction like `"Use instructions from skill: <name>"` if no text was provided
2. **Assistant message** — a synthetic tool call to the `skill` tool with `{"name":"<skillName>"}`
3. **Tool message** — the skill content (name, directory, and full instructions) in the same format as the `skill` tool response

This approach makes the LLM treat the skill content as a tool result it retrieved itself, which produces more reliable adherence to the skill instructions than injecting them as a plain user message.

**Compaction safety:** History compaction (`CompactIfNeeded`) runs *before* the synthetic messages are appended, so the skill content is never compacted away immediately after injection — even in long conversations near context capacity.

**Content vs Messages:** If a chat command returns both `Content` and `Messages`, the TUI displays a warning and `Messages` takes precedence (`Content` is ignored).

### Tab Completion

The `/skill` command supports tab completion for skill names:

- Type `/skill` + `Tab` to see all enabled skills
- Type `/skill <partial>` + `Tab` to complete matching skill names (e.g., `/skill cod` → `/skill coding`)
- Works with the `/sk` alias as well (e.g., `/sk cod` + `Tab`)
- Completion is case-insensitive (e.g., `/skill COD` matches "coding")
- When multiple skills match, a picker is shown for navigation with `↑`/`↓` arrows
- Completion works even when cursor is not at the end of the line (e.g., `/skill cod| text` completes the skill name)
- After completing a skill name, subsequent Tab presses fall back to file path completion

See [docs/chat_command.md](./chat_command.md) for complete command documentation.

## License

