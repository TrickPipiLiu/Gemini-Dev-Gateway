package security

import (
	"fmt"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// ParsedCall represents a single command invocation extracted from a strictly allowlisted shell AST.
type ParsedCall struct {
	Bin  string
	Args []string
}

// ParseSafeShellAST parses script with mvdan.cc/sh and enforces a STRICT AST NODE ALLOWLIST.
// Allowed constructs ONLY:
//   - Top-level File -> Stmt (no background &, no coprocess)
//   - BinaryCmd with operators: |, &&, ||
//   - CallExpr with no inline env assignments and literal-only words (no $VAR, $(...), <(...), $((...)), globs/expansions)
//   - Safe redirects: >, >>, 2>&1, 1>&2 where any file target resolves inside configured workspaces
func ParseSafeShellAST(script, cwd string, pg *PathGuard) ([]ParsedCall, error) {
	if strings.TrimSpace(script) == "" {
		return nil, fmt.Errorf("empty script")
	}

	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	file, err := parser.Parse(strings.NewReader(script), "")
	if err != nil {
		return nil, fmt.Errorf("shell AST parse error: %w", err)
	}
	if len(file.Stmts) == 0 {
		return nil, fmt.Errorf("no statements in script")
	}

	var calls []ParsedCall
	for _, stmt := range file.Stmts {
		if err := walkSafeStmt(stmt, cwd, pg, &calls); err != nil {
			return nil, err
		}
	}
	if len(calls) == 0 {
		return nil, fmt.Errorf("no executable commands found")
	}
	return calls, nil
}

func walkSafeStmt(stmt *syntax.Stmt, cwd string, pg *PathGuard, calls *[]ParsedCall) error {
	if stmt == nil {
		return fmt.Errorf("nil statement")
	}
	if stmt.Background {
		return fmt.Errorf("background operator '&' is not allowed in dev_shell_safe (use dev_bg)")
	}
	if stmt.Coprocess {
		return fmt.Errorf("coprocess is not allowed in dev_shell_safe")
	}
	for _, redir := range stmt.Redirs {
		if err := validateSafeRedirect(redir, cwd, pg); err != nil {
			return err
		}
	}
	return walkSafeCmd(stmt.Cmd, cwd, pg, calls)
}

func walkSafeCmd(cmd syntax.Command, cwd string, pg *PathGuard, calls *[]ParsedCall) error {
	switch c := cmd.(type) {
	case *syntax.BinaryCmd:
		switch c.Op {
		case syntax.Pipe, syntax.AndStmt, syntax.OrStmt:
			if err := walkSafeStmt(c.X, cwd, pg, calls); err != nil {
				return err
			}
			return walkSafeStmt(c.Y, cwd, pg, calls)
		default:
			return fmt.Errorf("binary operator %q is not allowlisted in dev_shell_safe", c.Op.String())
		}
	case *syntax.CallExpr:
		if len(c.Assigns) > 0 {
			return fmt.Errorf("inline environment assignments are not allowed in dev_shell_safe")
		}
		if len(c.Args) == 0 {
			return fmt.Errorf("empty command call")
		}
		words := make([]string, 0, len(c.Args))
		for _, w := range c.Args {
			lit, err := extractStrictLiteralWord(w)
			if err != nil {
				return err
			}
			words = append(words, lit)
		}
		*calls = append(*calls, ParsedCall{
			Bin:  words[0],
			Args: words[1:],
		})
		return nil
	default:
		return fmt.Errorf("shell construct %T is not allowlisted in dev_shell_safe", cmd)
	}
}

func extractStrictLiteralWord(w *syntax.Word) (string, error) {
	if w == nil {
		return "", fmt.Errorf("nil word")
	}
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, dp := range p.Parts {
				lit, ok := dp.(*syntax.Lit)
				if !ok {
					return "", fmt.Errorf("non-literal expansion %T inside double quotes is not allowed in dev_shell_safe", dp)
				}
				b.WriteString(lit.Value)
			}
		default:
			return "", fmt.Errorf("shell expansion %T is not allowlisted in dev_shell_safe", part)
		}
	}
	return b.String(), nil
}

func validateSafeRedirect(r *syntax.Redirect, cwd string, pg *PathGuard) error {
	if r == nil {
		return nil
	}
	switch r.Op {
	case syntax.DplOut: // 2>&1, 1>&2
		target, err := extractStrictLiteralWord(r.Word)
		if err != nil {
			return err
		}
		if target != "1" && target != "2" {
			return fmt.Errorf("fd duplication target %q is not allowed in dev_shell_safe", target)
		}
		return nil
	case syntax.RdrOut, syntax.AppOut: // >, >>
		target, err := extractStrictLiteralWord(r.Word)
		if err != nil {
			return err
		}
		if target == "/dev/null" {
			return nil
		}
		if _, err := pg.ValidateWorkspacePath(target, cwd); err != nil {
			return fmt.Errorf("redirect target %q is outside workspace or hard-denied: %w", target, err)
		}
		return nil
	default:
		return fmt.Errorf("redirect operator %q is not allowlisted in dev_shell_safe", r.Op.String())
	}
}
