package worker

import (
	"context"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func (s *store) previewWestgateSpell(ctx context.Context, request world.WestgatePreview) (expedition.SpellPreview, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return expedition.SpellPreview{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &request.Scope, true); err != nil {
		return expedition.SpellPreview{}, err
	}
	current, err := loadWestgate(ctx, tx, request.Scope)
	if err != nil {
		return expedition.SpellPreview{}, err
	}
	if current.revision == 0 || current.cycle != current.site.cycle {
		return expedition.SpellPreview{}, errWestgateMissing
	}
	if current.revision != request.Revision {
		return expedition.SpellPreview{}, errWestgateRevision
	}
	viewer := ""
	if len(current.state.Participants) > 0 {
		viewer = request.RulerID
	}
	preview, err := expedition.PreviewSpellFor(current.state, viewer, request.At)
	if err != nil {
		return expedition.SpellPreview{}, err
	}
	return preview, tx.Commit()
}
