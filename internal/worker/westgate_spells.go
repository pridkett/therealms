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
	if current.revision == 0 {
		return expedition.SpellPreview{}, errWestgateMissing
	}
	if current.revision != request.Revision {
		return expedition.SpellPreview{}, errWestgateRevision
	}
	preview, err := expedition.PreviewSpell(current.state, request.At)
	if err != nil {
		return expedition.SpellPreview{}, err
	}
	return preview, tx.Commit()
}
