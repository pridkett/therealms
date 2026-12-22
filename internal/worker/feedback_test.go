package worker

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

func TestInnRestoresEmptyQuiverWithoutInjury(t *testing.T) {
	cfg := testConfig(t)
	client, stop, ctx := runTimedWorld(t, cfg)
	ref, scope := createWestgateFounder(t, ctx, client, cfg.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Ranger})
	survey, err := client.SurveyFrontier(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, site := range survey.Sites {
		if !slices.ContainsFunc(survey.Known, func(tile frontier.Tile) bool { return tile.At == site.At }) {
			t.Fatal("offer outside surveyed territory")
		}
	}
	for _, site := range survey.Settlements {
		if site.PrimarySeat && !slices.ContainsFunc(survey.Known, func(tile frontier.Tile) bool { return tile.At == site.At && tile.Resource == site.Resource }) {
			t.Fatal("home output differs from tile")
		}
	}
	stop()
	editCampFixture(t, cfg, func(ctx context.Context, tx *sql.Tx) error {
		hero := &company.Heroes[0]
		if hero.Arrows() != 20 {
			t.Fatal(hero.Gear)
		}
		if err := spendFounderAmmunition(hero, "arrow", 20); err != nil {
			return err
		}
		_, err := founder.Save(ctx, tx, founderRuler(scope), company)
		return err
	})
	client, _, ctx = runTimedWorld(t, cfg)
	scope, err = client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	view := campOrder(t, ctx, client, scope, readCampView(t, ctx, client, scope), "begin", camp.Begin)
	result := campOrder(t, ctx, client, scope, view, "step", camp.Step)
	if !strings.Contains(result.Last.Text, "20 arrows") {
		t.Fatal(result)
	}
	after, err := client.Equipment(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	gear := visibleGear("here", after)
	if gear.Members[0].Arrows == nil || *gear.Members[0].Arrows != 20 {
		t.Fatal(gear)
	}
}

func TestVisibleLessonsAndProjects(t *testing.T) {
	if visibleGuild(world.GuildInstruction{}).Guidance == "" {
		t.Fatal("missing directions")
	}
	lesson := world.GuildLesson{Hero: founder.Hero{Name: "Ida", Experience: founder.Experience{Numerator: 405, Denominator: 2}}}
	g := visibleGuild(world.GuildInstruction{Hall: &world.PublicRuler{}, Lessons: []world.GuildLesson{lesson, lesson}})
	if g.Lessons[1].Hero.Name != "Ida (2)" || g.Lessons[0].Hero.Experience != 202.5 || !strings.Contains(g.Guidance, "town stores") {
		t.Fatal(g)
	}
	v := world.TownView{State: town.State{Completed: []string{"timber-landing", "settler-stores"}}, Projects: town.Catalog()}
	if len(availableProjects(v).Projects) != len(town.Catalog())-2 || len(v.Projects) != len(town.Catalog()) {
		t.Fatal(v)
	}
}

func TestCompactThreatAndMissionResult(t *testing.T) {
	before := expedition.State{Threat: &expedition.Threat{Kind: "dragon-breath", Cells: []expedition.Point{{X: 3, Y: 5}}}}
	scene := world.WestgateScene{Threat: before.Threat, Goals: before.Goals(), Title: "Siege", Objective: "Cross", Approach: expedition.ApproachToll, Initiative: []string{"hero", "foe"}}
	receipt := encounterReceipt("test", before, "", scene, nil)
	out := projectScene(scene)
	out.compact(&receipt)
	if !out.ThreatUnchanged || out.Threat != nil || receipt.Scene.Threat == nil {
		t.Fatal(out)
	}
	if !slices.Equal(out.Initiative, scene.Initiative) || len(out.Goals) != 0 || out.Title != "" || out.Approach != "" || out.Objective != "" || len(receipt.Scene.Goals) == 0 {
		t.Fatal(out)
	}
	scene.Goals[0].Done = !scene.Goals[0].Done
	changed := encounterReceipt("changed", before, "", scene, nil)
	out = projectScene(scene)
	out.compact(&changed)
	if len(out.Goals) == 0 {
		t.Fatal("lost objective progress")
	}
	scene.Threat = &expedition.Threat{Kind: "dragon-breath"}
	if encounterReceipt("test", before, "", scene, nil).ThreatUnchanged {
		t.Fatal("changed threat hidden")
	}
	r := projectResult(&expedition.Result{Outcome: expedition.Departed})
	if r.Outcome != "success" || r.Headline == "" || r.Rewards == "" {
		t.Fatal(r)
	}
	r = projectResult(&expedition.Result{Outcome: expedition.Withdrew, FoesSlain: true, Lost: []string{"Mara"}})
	if !strings.Contains(r.Headline, "rescue incomplete") {
		t.Fatal(r)
	}
}
