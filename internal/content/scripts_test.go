package content

import (
	"fmt"
	"strings"
	"testing"
)

func TestScriptProposesAnEscapeOnlyUnderItsDeclaredCondition(t *testing.T) {
	pack := Pack{Scripts: map[string]string{"flee": `def resolve(scene):
    if scene["hp"] <= 2 and scene["at_exit"]:
        return {"effect": "escape", "message": "The toll keeper flees."}
    return None
`}}
	if err := pack.compileScripts(); err != nil {
		t.Fatal(err)
	}
	for _, seated := range []bool{false, true} {
		got, err := pack.Propose("flee", CreatureTurn, HookScene{"hp": 2, "at_exit": seated})
		if err != nil || (got.Effect == Escape) != seated {
			t.Fatalf("proposal at exit %v = %+v, %v", seated, got, err)
		}
	}
	if _, err := pack.Propose("flee", InteractionAttempt, HookScene{}); err == nil {
		t.Fatal("an escape script ran during a player interaction")
	}
	if _, err := pack.Propose("flee", CreatureTurn, HookScene{"hp": []int{1}}); err == nil {
		t.Fatal("a nested value reached the script input")
	}
	if _, err := pack.Propose("flee", CreatureTurn, HookScene{}); err == nil || !strings.Contains(err.Error(), "flee") {
		t.Fatalf("missing input did not report the script binding: %v", err)
	}
}

func TestScriptRejectsUnboundedAndUnsupportedDefinitions(t *testing.T) {
	for _, statement := range []string{
		`return "too much" * 1000000000`,
		`return {"effect": "unknown"}`,
		`return {"effect": "allow", "message": "\x1b[A"}`,
		`return {"effect": scene["effect"]}`,
		`return resolve(scene)`,
		`return scene.clear()`,
		`load("outside", "something")`,
		"for item in scene:\n        return None",
		"def reserve(scene):\n        return None",
		"if " + strings.Repeat("True and ", 100) + "True:\n        return None",
	} {
		t.Run(fmt.Sprint(len(statement), " ", statement[:min(24, len(statement))]), func(t *testing.T) {
			if _, err := compileScript("invalid", "def resolve(scene):\n    "+statement); err == nil {
				t.Fatalf("invalid script compiled: %s", statement)
			}
		})
	}
}
