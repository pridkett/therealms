package expedition

import "slices"

// SignatureSite contains the information available before a company enters.
type SignatureSite struct {
	ID, Name, Objective, Arrival string
	Routes                       [2]string
	Hex                          [2]int
	// Briefing names the picture shown before entering.
	Briefing string
}

const (
	TannerySite = "cinder-tannery"
	LibrarySite = "lantern-archive"
	FerrySite   = "bellwater-fort"
	CastleSite  = "sunbreak-hall"
	AmbushSite  = "roadside-ambush"

	SignatureNorth Approach = "north"
	SignatureSouth Approach = "south"
	// SignatureNamespace names signature packs in saved encounters.
	SignatureNamespace = "signature-encounters"
)

// builtinLayout returns a site from the shipped pack. Encounters saved before
// sites came from packs carry no layout of their own and use this one.
func builtinLayout(id string) (SignatureLayout, bool) {
	if _, err := BuiltinSignatures(); err != nil {
		panic(err) // the shipped pack is checked by tests
	}
	layout, ok := builtin.layouts[id]
	return layout, ok
}

// layout is the site this encounter was started with.
func (s *SignatureState) layout() SignatureLayout {
	if s.Layout != nil {
		return *s.Layout
	}
	layout, _ := builtinLayout(s.Site)
	return layout
}

// SignatureSites lists the rescue sites in the shipped pack.
func SignatureSites() []SignatureSite {
	pack, err := BuiltinSignatures()
	if err != nil {
		panic(err)
	}
	return pack.RescueSites()
}

// SignatureSiteByID reports whether id names a signature site, with its
// details from the shipped pack.
func SignatureSiteByID(id string) (SignatureSite, bool) {
	layout, ok := builtinLayout(id)
	return layout.site(), ok
}

// Site looks a site up in this pack.
func (p SignaturePack) Site(id string) (SignatureSite, bool) {
	layout, ok := p.layout(id)
	return layout.site(), ok
}

// SignatureName and SignatureObjective describe the site an encounter was
// started at, in its pack's words.
func (s State) SignatureName() string { return s.Signature.layout().Name }

func (s State) SignatureObjective() string { return s.Signature.layout().objective() }

// ValidSignatureID reports whether id could name a signature site.
func ValidSignatureID(id string) bool {
	return siteID.MatchString(id) && !slices.Contains(reservedSites, id)
}

// SignatureSite describes the site this encounter was started at.
func (s State) SignatureSite() SignatureSite { return s.Signature.layout().site() }

// SignatureLook and SignatureOutdoors tell the screen how to draw the room.
func (s State) SignatureLook() (string, bool) {
	layout := s.Signature.layout()
	if layout.ID == AmbushSite {
		return "ambush", true
	}
	return layout.Look, layout.Outdoors
}
