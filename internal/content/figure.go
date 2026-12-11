package content

// Figure dresses a person the way a founder is dressed: a body from an
// ancestry, a class's kit, and a few choices of colour and hair. People in a
// pack (keepers, watchmen, crew) are drawn from these parts, so they share
// the heroes' style and a cloak or weapon changes with one line of data.
type Figure struct {
	Class    string `json:"class"`
	Ancestry string `json:"ancestry"`
	Gender   string `json:"gender,omitempty"`
	Kit      string `json:"kit,omitempty"`
	Armor    string `json:"armor,omitempty"`
	Shield   *bool  `json:"shield,omitempty"`
	// Weapon is what the figure holds, when it differs from the kit's.
	Weapon string `json:"weapon,omitempty"`
	// Cloak is a founder palette name or a #rrggbb colour.
	Cloak      string `json:"cloak,omitempty"`
	Hair       string `json:"hair,omitempty"`
	Face       string `json:"face,omitempty"`
	FacialHair string `json:"facial_hair,omitempty"`
	Scar       bool   `json:"scar,omitempty"`
	// Faces is "west" for a figure drawn turned toward the west; figures
	// face east by default, as the heroes do.
	Faces string `json:"faces,omitempty"`
}
