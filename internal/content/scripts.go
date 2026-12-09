package content

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

type HookTrigger string

const (
	CreatureTurn       HookTrigger = "creature_turn"
	InteractionAttempt HookTrigger = "interaction_attempt"
)

type Effect string

const (
	Escape Effect = "escape"
	Allow  Effect = "allow"
	Deny   Effect = "deny"
)

type HookScene map[string]any

type Proposal struct {
	Effect  Effect
	Message string
}

const (
	maxScriptBytes = 4096
	maxScriptNodes = 128
	maxScriptSteps = 1024
	maxSceneFields = 32
	maxMessage     = 160
)

type compiledScript struct {
	function *starlark.Function
	effects  map[Effect]bool
}

// Propose evaluates a validated hook against an immutable copy of the current
// scene. The caller owns the authority to apply the returned game effect.
func (p Pack) Propose(id string, trigger HookTrigger, scene HookScene) (Proposal, error) {
	if id == "" {
		return Proposal{}, nil
	}
	if err := p.checkScript(id, trigger); err != nil {
		return Proposal{}, err
	}
	script := p.compiled[id]
	if len(scene) >= maxSceneFields {
		return Proposal{}, fmt.Errorf("script %q exceeds the %d-field scene limit", id, maxSceneFields)
	}
	input := starlark.NewDict(len(scene) + 1)
	for key, field := range scene {
		if key == "trigger" || !identifier.MatchString(strings.ReplaceAll(key, "_", "-")) {
			return Proposal{}, fmt.Errorf("script %q received invalid scene field %q", id, key)
		}
		var value starlark.Value
		switch v := field.(type) {
		case string:
			if len(v) > maxScriptBytes {
				return Proposal{}, fmt.Errorf("script %q received oversized scene field %q", id, key)
			}
			value = starlark.String(v)
		case bool:
			value = starlark.Bool(v)
		case int:
			value = starlark.MakeInt(v)
		default:
			return Proposal{}, fmt.Errorf("script %q received non-scalar scene field %q", id, key)
		}
		if err := input.SetKey(starlark.String(key), value); err != nil {
			return Proposal{}, err
		}
	}
	if err := input.SetKey(starlark.String("trigger"), starlark.String(trigger)); err != nil {
		return Proposal{}, err
	}
	input.Freeze()
	result, err := starlark.Call(scriptThread(id), script.function, starlark.Tuple{input}, nil)
	if err != nil {
		return Proposal{}, fmt.Errorf("script %q: %w", id, err)
	}
	if result == starlark.None {
		return Proposal{}, nil
	}
	dict, ok := result.(*starlark.Dict)
	if !ok {
		return Proposal{}, fmt.Errorf("script %q returned a non-proposal value", id)
	}
	effect, _, _ := dict.Get(starlark.String("effect"))
	message, _, _ := dict.Get(starlark.String("message"))
	name, _ := starlark.AsString(effect)
	text, _ := starlark.AsString(message)
	return Proposal{Effect: Effect(name), Message: text}, nil
}

func (p Pack) checkScript(id string, trigger HookTrigger) error {
	if trigger != CreatureTurn && trigger != InteractionAttempt {
		return fmt.Errorf("unknown script trigger %q", trigger)
	}
	script, ok := p.compiled[id]
	if !ok {
		return fmt.Errorf("unknown script %q", id)
	}
	for _, effect := range []Effect{Escape, Allow, Deny} {
		if !script.effects[effect] {
			continue
		}
		if trigger == CreatureTurn && effect == Escape || trigger == InteractionAttempt && (effect == Allow || effect == Deny) {
			continue
		}
		return fmt.Errorf("script %q cannot propose %q during %q", id, effect, trigger)
	}
	return nil
}

func scriptThread(name string) *starlark.Thread {
	thread := &starlark.Thread{Name: name}
	thread.SetMaxExecutionSteps(maxScriptSteps)
	return thread
}

func compileScript(id, source string) (compiledScript, error) {
	if strings.TrimSpace(source) == "" || len(source) > maxScriptBytes {
		return compiledScript{}, fmt.Errorf("expected 1 to %d bytes of source", maxScriptBytes)
	}
	file, err := (&syntax.FileOptions{}).Parse(id+".star", source, 0)
	if err != nil {
		return compiledScript{}, err
	}
	if len(file.Stmts) != 1 {
		return compiledScript{}, fmt.Errorf("expected exactly one resolve(scene) function")
	}
	root, ok := file.Stmts[0].(*syntax.DefStmt)
	if !ok || root.Name.Name != "resolve" || len(root.Params) != 1 || !named(root.Params[0], "scene") {
		return compiledScript{}, fmt.Errorf("expected exactly one resolve(scene) function")
	}
	effects := make(map[Effect]bool)
	if err := validateScriptSyntax(root, effects); err != nil {
		return compiledScript{}, err
	}
	program, err := starlark.FileProgram(file, func(string) bool { return false })
	if err != nil {
		return compiledScript{}, err
	}
	names, err := program.Init(scriptThread(id), nil)
	if err != nil {
		return compiledScript{}, err
	}
	function := names["resolve"].(*starlark.Function)
	function.Freeze()
	return compiledScript{function: function, effects: effects}, nil
}

func named(node syntax.Expr, name string) bool {
	id, ok := node.(*syntax.Ident)
	return ok && id.Name == name
}

func stringLiteral(node syntax.Expr) (string, bool) {
	literal, ok := node.(*syntax.Literal)
	if !ok || literal.Token != syntax.STRING {
		return "", false
	}
	return literal.Value.(string), true
}

// Restrict the syntax as well as interpreter steps. A single general-purpose
// Starlark operation could otherwise allocate unbounded memory before it ticks.
func validateScriptSyntax(root *syntax.DefStmt, effects map[Effect]bool) error {
	var invalid error
	nodes := 0
	syntax.Walk(root, func(node syntax.Node) bool {
		if invalid != nil || node == nil {
			return false
		}
		nodes++
		if nodes > maxScriptNodes {
			invalid = fmt.Errorf("script exceeds %d syntax nodes", maxScriptNodes)
			return false
		}
		allowed := false
		switch child := node.(type) {
		case *syntax.DefStmt:
			allowed = child == root
		case *syntax.IfStmt, *syntax.ParenExpr, *syntax.DictExpr, *syntax.DictEntry:
			allowed = true
		case *syntax.ReturnStmt:
			allowed = true
			invalid = validateProposalSyntax(child.Result, effects)
		case *syntax.Ident:
			switch child.Name {
			case "resolve", "scene", "None", "True", "False":
				allowed = true
			}
		case *syntax.Literal:
			allowed = child.Token == syntax.STRING || child.Token == syntax.INT
		case *syntax.IndexExpr:
			_, constantKey := stringLiteral(child.Y)
			allowed = named(child.X, "scene") && constantKey
		case *syntax.UnaryExpr:
			allowed = child.Op == syntax.NOT
		case *syntax.BinaryExpr:
			switch child.Op {
			case syntax.AND, syntax.OR, syntax.EQL, syntax.NEQ, syntax.LT, syntax.LE, syntax.GT, syntax.GE:
				allowed = true
			}
		}
		if !allowed {
			invalid = fmt.Errorf("%s uses unsupported script syntax", syntax.Start(node))
		}
		return invalid == nil
	})
	return invalid
}

func validateProposalSyntax(result syntax.Expr, effects map[Effect]bool) error {
	if result == nil || named(result, "None") {
		return nil
	}
	dict, ok := result.(*syntax.DictExpr)
	if !ok {
		return fmt.Errorf("resolve must return None or a proposal dictionary")
	}
	var effect Effect
	seen := make(map[string]bool, len(dict.List))
	for _, field := range dict.List {
		entry, ok := field.(*syntax.DictEntry)
		if !ok {
			return fmt.Errorf("resolve must return a literal proposal dictionary")
		}
		key, keyOK := stringLiteral(entry.Key)
		value, valueOK := stringLiteral(entry.Value)
		if !keyOK || !valueOK || seen[key] {
			return fmt.Errorf("proposals need unique string keys and literal string values")
		}
		seen[key] = true
		switch key {
		case "effect":
			effect = Effect(value)
		case "message":
			if utf8.RuneCountInString(value) > maxMessage || strings.ContainsFunc(value, unicode.IsControl) {
				return fmt.Errorf("script message must fit in %d visible characters", maxMessage)
			}
		default:
			return fmt.Errorf("unknown proposal field %q", key)
		}
	}
	switch effect {
	case Escape, Allow, Deny:
		effects[effect] = true
		return nil
	default:
		return fmt.Errorf("unknown proposal effect %q", effect)
	}
}
