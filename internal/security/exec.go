package security

import (
	"context"
	"sort"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

// Rule represents a single command pattern rule.
type Rule struct {
	pattern string // original pattern string (e.g., "rm *")
	access  string // "rw", "ro", "ask", "deny"
}

// ExecGuard checks shell commands against configured pattern rules.
type ExecGuard struct {
	rules   []Rule                                                 // sorted by specificity (most specific first)
	askFunc func(ctx context.Context, command, reason string) bool // callback for "ask" mode; nil = always deny
}

// NewExecGuard creates a new ExecGuard from config.
// Reads guard.exec map and sorts rules by specificity (longer patterns first).
// If guard.enable is false, returns an inactive guard (all commands allowed).
// If no rules are configured, the guard is inactive (all commands allowed).
func NewExecGuard(cfg plugin.Config) *ExecGuard {
	// If guard is disabled, return inactive guard (all commands allowed)
	if !cfg.Bool("guard.enable") {
		return &ExecGuard{}
	}

	ruleMap := cfg.Map("guard.exec")
	if len(ruleMap) == 0 {
		return &ExecGuard{}
	}

	rules := make([]Rule, 0, len(ruleMap))
	for pattern, access := range ruleMap {
		rules = append(rules, Rule{
			pattern: pattern,
			access:  access,
		})
	}

	// Sort by specificity: longer patterns first, then patterns without * before patterns with *
	sort.Slice(rules, func(i, j int) bool {
		// First compare by length (longer = more specific)
		if len(rules[i].pattern) != len(rules[j].pattern) {
			return len(rules[i].pattern) > len(rules[j].pattern)
		}
		// Same length: prefer patterns without wildcards
		iHasWild := strings.Contains(rules[i].pattern, "*")
		jHasWild := strings.Contains(rules[j].pattern, "*")
		if iHasWild != jHasWild {
			return !iHasWild // non-wildcard first
		}
		return false
	})

	return &ExecGuard{rules: rules}
}

// SetAskFunc sets the callback for "ask" mode.
// If nil, "ask" is treated as forbidden.
func (g *ExecGuard) SetAskFunc(fn func(ctx context.Context, command, reason string) bool) {
	g.askFunc = fn
}

// Check verifies if the given command is allowed based on configured rules.
// Returns ErrForbidden if the command is denied.
// The isReadonly parameter indicates whether the system is in read-only mode.
// The context is passed to the "ask" callback so cancellation interrupts
// pending confirmations.
func (g *ExecGuard) Check(ctx context.Context, command string, isReadonly bool) error {
	// No rules = no restrictions
	if len(g.rules) == 0 {
		return nil
	}

	// Parse the command using mvdan.cc/sh/v3
	parser := syntax.NewParser()
	file, err := parser.Parse(strings.NewReader(command), "")
	if err != nil {
		// If parsing fails, treat as forbidden (conservative approach)
		return ErrForbidden
	}

	// Extract and check each sub-command
	for _, stmt := range file.Stmts {
		if err := g.checkStmt(ctx, stmt, isReadonly); err != nil {
			return err
		}
	}

	return nil
}

// checkStmt checks a single statement from the parsed AST.
func (g *ExecGuard) checkStmt(ctx context.Context, stmt *syntax.Stmt, isReadonly bool) error {
	// Check output redirections before anything else — applies to all statement types
	if err := g.checkRedirs(stmt, isReadonly); err != nil {
		return err
	}

	if stmt.Cmd == nil {
		return nil
	}

	switch cmd := stmt.Cmd.(type) {
	case *syntax.CallExpr:
		// Check if this is a test command: [ ... ] or [[ ... ]]
		if g.isTestCommand(cmd) {
			return nil
		}
		// Extract command string from CallExpr
		cmdStr, hasDynamic := g.extractCallExprString(cmd)
		if cmdStr == "" {
			return nil
		}
		// If the command contains dynamic parts (expansions, substitutions),
		// try to match with wildcard patterns
		if hasDynamic {
			return g.checkCommandWithWildcard(ctx, cmdStr, isReadonly)
		}
		return g.checkCommand(ctx, cmdStr, isReadonly)

	case *syntax.BinaryCmd:
		// Handle binary operators: && (and), || (or), | (pipe)
		// Recursively check both sides - if ANY command is forbidden, the whole pipeline fails
		if err := g.checkStmt(ctx, cmd.X, isReadonly); err != nil {
			return err
		}
		return g.checkStmt(ctx, cmd.Y, isReadonly)

	case *syntax.IfClause:
		// Check condition and branches
		for _, cond := range cmd.Cond {
			if err := g.checkStmt(ctx, cond, isReadonly); err != nil {
				return err
			}
		}
		for _, thenStmt := range cmd.Then {
			if err := g.checkStmt(ctx, thenStmt, isReadonly); err != nil {
				return err
			}
		}
		if cmd.Else != nil {
			return g.checkElseClause(ctx, cmd.Else, isReadonly)
		}

	case *syntax.WhileClause:
		// Check condition and body
		for _, cond := range cmd.Cond {
			if err := g.checkStmt(ctx, cond, isReadonly); err != nil {
				return err
			}
		}
		for _, bodyStmt := range cmd.Do {
			if err := g.checkStmt(ctx, bodyStmt, isReadonly); err != nil {
				return err
			}
		}

	case *syntax.ForClause:
		// Check body
		for _, bodyStmt := range cmd.Do {
			if err := g.checkStmt(ctx, bodyStmt, isReadonly); err != nil {
				return err
			}
		}

	case *syntax.CaseClause:
		// Check each case item
		for _, caseItem := range cmd.Items {
			for _, itemStmt := range caseItem.Stmts {
				if err := g.checkStmt(ctx, itemStmt, isReadonly); err != nil {
					return err
				}
			}
		}

	case *syntax.Subshell:
		// Check statements inside subshell
		for _, subStmt := range cmd.Stmts {
			if err := g.checkStmt(ctx, subStmt, isReadonly); err != nil {
				return err
			}
		}

	case *syntax.Block:
		// Check statements inside block { }
		for _, blockStmt := range cmd.Stmts {
			if err := g.checkStmt(ctx, blockStmt, isReadonly); err != nil {
				return err
			}
		}

	case *syntax.ArithmCmd, *syntax.TestClause, *syntax.DeclClause:
		// These are safe (arithmetic, test, variable declarations)
		return nil

	default:
		// Unknown command type - treat as forbidden in allowlist mode
		return ErrForbidden
	}

	return nil
}

// checkRedirs checks if a statement contains output redirections that write to files.
// In readonly mode, blocks redirections that write to files (>, >>, &>, &>>).
// Input redirections (<, <<, <<<) are allowed.
func (g *ExecGuard) checkRedirs(stmt *syntax.Stmt, isReadonly bool) error {
	if !isReadonly || len(stmt.Redirs) == 0 {
		return nil
	}

	for _, redir := range stmt.Redirs {
		switch redir.Op {
		case syntax.RdrOut, syntax.AppOut, syntax.RdrAll, syntax.AppAll, syntax.RdrClob:
			// Output redirections that write to files
			return ErrForbidden
		case syntax.RdrInOut:
			// <> opens file for read-write (creates if not exists) — must block
			return ErrForbidden
		case syntax.DplOut:
			// >& can duplicate fd (safe: >&2, 2>&1), close fd (safe: >&-), or write to file (unsafe: >& /tmp/file)
			if !g.isNumericRedirTarget(redir) && !g.isCloseRedirTarget(redir) {
				return ErrForbidden
			}
		}
	}

	return nil
}

// isNumericRedirTarget checks if a redirection target is a numeric file descriptor.
func (g *ExecGuard) isNumericRedirTarget(redir *syntax.Redirect) bool {
	if redir.Word == nil || len(redir.Word.Parts) != 1 {
		return false
	}
	lit, ok := redir.Word.Parts[0].(*syntax.Lit)
	if !ok {
		return false
	}
	for _, c := range lit.Value {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(lit.Value) > 0
}

// isCloseRedirTarget checks if a redirection target is "-" (close fd).
func (g *ExecGuard) isCloseRedirTarget(redir *syntax.Redirect) bool {
	if redir.Word == nil || len(redir.Word.Parts) != 1 {
		return false
	}
	lit, ok := redir.Word.Parts[0].(*syntax.Lit)
	if !ok {
		return false
	}
	return lit.Value == "-"
}

// checkElseClause recursively checks else/elif clauses.
func (g *ExecGuard) checkElseClause(ctx context.Context, elseClause *syntax.IfClause, isReadonly bool) error {
	for _, cond := range elseClause.Cond {
		if err := g.checkStmt(ctx, cond, isReadonly); err != nil {
			return err
		}
	}
	for _, thenStmt := range elseClause.Then {
		if err := g.checkStmt(ctx, thenStmt, isReadonly); err != nil {
			return err
		}
	}
	if elseClause.Else != nil {
		return g.checkElseClause(ctx, elseClause.Else, isReadonly)
	}
	return nil
}

// extractCallExprString extracts the command string from a CallExpr.
// Returns the extracted command string and a boolean indicating if the command
// contains dynamic parts (expansions, substitutions) that couldn't be fully extracted.
func (g *ExecGuard) extractCallExprString(cmd *syntax.CallExpr) (string, bool) {
	if len(cmd.Args) == 0 {
		return "", false
	}

	// Build the command string from all arguments
	var parts []string
	hasDynamic := false
	for _, arg := range cmd.Args {
		// Extract literal value from word
		wordStr, dynamic := g.extractWordString(arg)
		if dynamic {
			hasDynamic = true
		}
		if wordStr != "" {
			parts = append(parts, wordStr)
		}
	}

	return strings.Join(parts, " "), hasDynamic
}

// extractWordString extracts the string representation of a Word.
// Returns the extracted string and a boolean indicating if the word contains
// dynamic parts (expansions, substitutions) that couldn't be fully extracted.
func (g *ExecGuard) extractWordString(word *syntax.Word) (string, bool) {
	var parts []string
	hasDynamic := false
	for _, wp := range word.Parts {
		switch p := wp.(type) {
		case *syntax.Lit:
			parts = append(parts, p.Value)
		case *syntax.SglQuoted:
			parts = append(parts, "'"+p.Value+"'")
		case *syntax.DblQuoted:
			// For double-quoted strings, extract the parts
			var quoted []string
			for _, qPart := range p.Parts {
				if lit, ok := qPart.(*syntax.Lit); ok {
					quoted = append(quoted, lit.Value)
				}
			}
			parts = append(parts, `"`+strings.Join(quoted, "")+`"`)
		case *syntax.ParamExp, *syntax.CmdSubst, *syntax.ArithmExp:
			// For expansions and command substitutions, mark as dynamic
			// but don't include them in the extracted string
			hasDynamic = true
		default:
			// For other complex types, mark as dynamic
			hasDynamic = true
		}
	}
	return strings.Join(parts, ""), hasDynamic
}

// checkCommand checks a single command string against the rules.
func (g *ExecGuard) checkCommand(ctx context.Context, cmdStr string, isReadonly bool) error {
	// Find the first matching rule (rules are pre-sorted by specificity)
	for _, rule := range g.rules {
		if g.matchPattern(rule.pattern, cmdStr) {
			return g.applyRule(ctx, rule, cmdStr, isReadonly)
		}
	}

	// No matching rule found - treat as "ask" mode
	if g.askFunc != nil {
		if g.askFunc(ctx, cmdStr, "command not in rule list, requires confirmation") {
			return nil
		}
		return ErrForbidden
	}

	// No askFunc (non-TUI mode) - forbid by default
	return ErrForbidden
}

// checkCommandWithWildcard checks a command that contains dynamic parts.
// It tries to match the command with wildcard patterns by appending " *" to the
// extracted command name, allowing patterns like "echo *" to match "echo" with
// dynamic arguments.
func (g *ExecGuard) checkCommandWithWildcard(ctx context.Context, cmdStr string, isReadonly bool) error {
	// First try exact match (in case there's a rule for just the command name)
	for _, rule := range g.rules {
		if g.matchPattern(rule.pattern, cmdStr) {
			return g.applyRule(ctx, rule, cmdStr, isReadonly)
		}
	}

	// Try matching with wildcard: "cmd *" pattern
	cmdWithWildcard := cmdStr + " *"
	for _, rule := range g.rules {
		if g.matchPattern(rule.pattern, cmdWithWildcard) {
			return g.applyRule(ctx, rule, cmdStr, isReadonly)
		}
	}

	// No matching rule found - treat as "ask" mode
	if g.askFunc != nil {
		if g.askFunc(ctx, cmdStr, "command not in rule list, requires confirmation") {
			return nil
		}
		return ErrForbidden
	}

	// No askFunc (non-TUI mode) - forbid by default
	return ErrForbidden
}

// isTestCommand checks if a CallExpr is a test command ([ ... ] or [[ ... ]]).
func (g *ExecGuard) isTestCommand(cmd *syntax.CallExpr) bool {
	if len(cmd.Args) == 0 {
		return false
	}

	// Get the first argument
	firstArg := cmd.Args[0]
	if len(firstArg.Parts) == 0 {
		return false
	}

	// Check if it's a literal "[" or "[["
	lit, ok := firstArg.Parts[0].(*syntax.Lit)
	if !ok {
		return false
	}

	return lit.Value == "[" || lit.Value == "[["
}

// matchPattern checks if a command string matches a pattern.
// Unlike filepath.Match, the * wildcard matches any characters including path separators.
func (g *ExecGuard) matchPattern(pattern, cmdStr string) bool {
	// Exact match
	if pattern == cmdStr {
		return true
	}

	// Handle "*" wildcard - matches everything
	if pattern == "*" {
		return true
	}

	// Handle "cmd *" pattern - matches cmd with any arguments (or just cmd)
	if before, ok := strings.CutSuffix(pattern, " *"); ok {
		prefix := before
		// Match "cmd" exactly or "cmd ..." with arguments
		return cmdStr == prefix || strings.HasPrefix(cmdStr, prefix+" ")
	}

	// Handle "* suffix" pattern - matches anything ending with suffix
	if after, ok := strings.CutPrefix(pattern, "* "); ok {
		suffix := after
		return strings.HasSuffix(cmdStr, " "+suffix) || cmdStr == suffix
	}

	// Handle "prefix * suffix" pattern
	if strings.Contains(pattern, " * ") {
		parts := strings.SplitN(pattern, " * ", 2)
		prefix := parts[0]
		suffix := parts[1]
		return strings.HasPrefix(cmdStr, prefix+" ") && strings.HasSuffix(cmdStr, " "+suffix)
	}

	// No wildcard - exact match only
	return false
}

// applyRule applies a rule's access mode and returns appropriate error.
func (g *ExecGuard) applyRule(ctx context.Context, rule Rule, cmdStr string, isReadonly bool) error {
	switch rule.access {
	case "ro":
		// Read-only command - always allowed (can run in any mode)
		return nil

	case "rw":
		// Read-write command - allowed only when NOT in read-only mode
		if !isReadonly {
			return nil
		}
		return ErrForbidden

	case "ask":
		// Call askFunc if available
		if g.askFunc == nil {
			return ErrForbidden
		}
		if g.askFunc(ctx, cmdStr, "command requires confirmation") {
			return nil
		}
		return ErrForbidden

	case "deny":
		// Always forbidden
		return ErrForbidden

	default:
		// Unknown access mode - treat as forbidden
		return ErrForbidden
	}
}
