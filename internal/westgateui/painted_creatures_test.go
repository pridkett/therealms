package westgateui

import (
	"bytes"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
)

func TestPaintedCreaturesPoseFromTheirSheets(t *testing.T) {
	boar := expedition.Actor{ID: "reed-boar", Definition: "reed-boar", Kind: "boar", Team: expedition.Foes, HP: 6, MaxHP: 6}
	idle := paintedCreature(boar, creaturePose(boar, nil, ""))
	if idle == nil {
		t.Fatal("the boar should be drawn from its painted sheet")
	}
	threatened := creaturePose(boar, &expedition.Threat{Actor: "reed-boar"}, "")
	boar.HP = 0
	if creaturePose(boar, nil, "") != poseFallen || threatened != poseTell {
		t.Fatal("a beaten boar should lie in its fallen pose, and a threatening one show its tell")
	}
	if fallen := paintedCreature(boar, poseFallen); bytes.Equal(fallen.Pix, idle.Pix) {
		t.Fatal("the fallen pose should differ from idle")
	}
	troll := expedition.Actor{ID: "vat-troll", Kind: "vat-troll", Team: expedition.Foes, HP: 9, MaxHP: 9}
	if creaturePose(troll, nil, "troll-rising") != poseSpecial {
		t.Fatal("the troll's rising frame should use its special pose")
	}
	slinger := expedition.Actor{ID: "reed-slinger", Definition: "reed-slinger", Kind: "slinger", Team: expedition.Foes, HP: 5, MaxHP: 5}
	other := slinger
	other.Appearance = 1
	if bytes.Equal(paintedCreature(slinger, poseIdle).Pix, paintedCreature(other, poseIdle).Pix) {
		t.Fatal("a slinger's seed should choose between its two coats")
	}
	if paintedCreature(expedition.Actor{Kind: "stray"}, poseIdle) != nil {
		t.Fatal("a creature without a sheet should keep its old art")
	}
}
