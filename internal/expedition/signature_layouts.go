package expedition

// SignatureSite contains the information available before a company enters.
type SignatureSite struct {
	ID, Name, Objective, Arrival string
	Routes                       [2]string
	Hex                          [2]int
}

const (
	TannerySite = "cinder-tannery"
	LibrarySite = "lantern-archive"
	FerrySite   = "bellwater-fort"
	CastleSite  = "sunbreak-hall"
	AmbushSite  = "roadside-ambush"

	SignatureNorth   Approach = "north"
	SignatureSouth   Approach = "south"
	SignatureVersion          = "1.0.0"
)

type signatureLayout struct {
	SignatureSite
	terrain [Height]string
	exits   [2]Point
	crew    []Actor
	foes    []Actor
	fixture Point
	feature Action
	object  string
	toggle  Point
}

var signatureLayouts = [...]signatureLayout{
	{
		SignatureSite: SignatureSite{ID: TannerySite, Name: "Cinder Tannery",
			Objective: "Escort apprentice Sella to either street door.",
			Arrival:   "Smoke hangs over the tanning vats. Sella calls from the drying racks.",
			Routes:    [2]string{"Vat passage", "Ash-cart doors"}, Hex: [2]int{1, 0}},
		terrain: [Height]string{
			"################",
			"#......#.......#",
			"......,#.......#",
			"#..##..........#",
			"#..##..#,......#",
			"#......#.......#",
			"#......#..,,...#",
			"#..##..#.......#",
			"#..##..........#",
			"......,#.......#",
			"#......#.......#",
			"################",
		},
		exits: [2]Point{{1, 3}, {1, 10}},
		crew:  []Actor{signatureCivilian("sella", "Sella", Point{13, 8}, 6)},
		foes:  []Actor{signatureFoe("vat-troll", "Vat troll", "vat-troll", Point{8, 9}, 7, 10, 4)},
	},
	{
		SignatureSite: SignatureSite{ID: LibrarySite, Name: "Lantern Archive",
			Objective: "Recover the tide ledger and guide scholar Oren out.",
			Arrival:   "A voice repeats the shelf numbers. Oren answers from the reading desk.",
			Routes:    [2]string{"Upper catalog aisle", "Copyists' aisle"}, Hex: [2]int{1, -1}},
		terrain: [Height]string{
			"################",
			"#..............#",
			"......#..#,....#",
			"#.....#..#.....#",
			"#.....#..#.....#",
			"#.....#..#.....#",
			"#.....#,.......#",
			"#.....#..#.....#",
			"#.....#..#.....#",
			"......#..#.....#",
			"#..............#",
			"################",
		},
		exits:   [2]Point{{1, 3}, {1, 10}},
		crew:    []Actor{signatureCivilian("oren", "Oren", Point{13, 6}, 6)},
		foes:    []Actor{signatureFoe("index-apparition", "Index apparition", "apparition", Point{10, 7}, 13, 12, 5)},
		fixture: Point{6, 7}, feature: MoveBookcase, object: "rolling-bookcase", toggle: Point{7, 7},
	},
	{
		SignatureSite: SignatureSite{ID: FerrySite, Name: "Bellwater Ferry Fort",
			Objective: "Get both ferry passengers aboard. Use the portcullis to slow the defenders.",
			Arrival:   "The ferry boy rings once. The old watch stir at the east breach.",
			Routes:    [2]string{"Ferry quay", "Under the west rampart"}, Hex: [2]int{2, 0}},
		terrain: [Height]string{
			"################",
			"#,....#..#.....#",
			"......#..#.....#",
			"#..............#",
			"#.....#..#.....#",
			"#.....#..#.....#",
			"#.....#..#.....#",
			"#.....#..#.....#",
			"#..............#",
			"......#..#.....#",
			"#.....#..#.....#",
			"################",
		},
		exits: [2]Point{{1, 3}, {1, 10}},
		crew:  []Actor{signatureCivilian("tovis", "Tovis", Point{12, 4}, 6), signatureCivilian("mara-ferry", "Mara", Point{12, 9}, 7)},
		foes: []Actor{
			signatureFoe("north-watch", "North watch defender", "bellwater-watch", Point{12, 2}, 11, 12, 5),
			signatureFoe("south-watch", "South watch defender", "bellwater-watch", Point{13, 9}, 11, 12, 5),
		},
		fixture: Point{5, 4}, feature: LowerPortcullis, object: "portcullis-lever", toggle: Point{7, 4},
	},
	{
		SignatureSite: SignatureSite{ID: CastleSite, Name: "Sunbreak Audience Hall",
			Objective: "Escort wounded herald Fen through the doors or the recessed passage.",
			Arrival:   "The dragon draws its head low over the dais. Fen answers from the open floor.",
			Routes:    [2]string{"Audience doors", "Window passage"}, Hex: [2]int{3, 0}},
		terrain: [Height]string{
			"################",
			"#.r..r..r......#",
			"......,,.......#",
			"#...#..........#",
			"#...#..........#",
			"#..............#",
			"#..............#",
			"#...#..........#",
			"#...#..........#",
			"...r..r..r.....#",
			"#.r..r..r......#",
			"################",
		},
		exits: [2]Point{{1, 3}, {1, 10}},
		crew:  []Actor{signatureCivilian("fen", "Fen", Point{10, 7}, 4)},
		foes:  []Actor{signatureFoe("sunbreak-dragon", "Sunbreak dragon", "sunbreak-dragon", Point{13, 6}, 26, 14, 4)},
	},
}

var roadsideAmbush = signatureLayout{
	SignatureSite: SignatureSite{ID: AmbushSite, Name: "Roadside ambush",
		Objective: "Drive off the attackers or fall back to the western edge.",
		Arrival:   "A hunting pack rushes from cover. Fight it off or withdraw to the west."},
	terrain: [Height]string{
		"################",
		"#..............#",
		"....,..........#",
		"#......##......#",
		"#....,,##..,,..#",
		"#..............#",
		"#..............#",
		"#..,......##...#",
		"#.........##...#",
		"....,,.........#",
		"#..............#",
		"################",
	},
	exits: [2]Point{{1, 3}, {1, 10}},
	foes: []Actor{
		signatureFoe("brush-runner", "Brush runner", "runner", Point{7, 3}, 6, 10, 5),
		signatureFoe("ridge-runner", "Ridge runner", "runner", Point{7, 7}, 6, 10, 5),
	},
}

func signatureCivilian(id, name string, at Point, hp int) Actor {
	return Actor{ID: id, Name: name, Kind: "engineer", Team: Crew, At: at,
		HP: hp, MaxHP: 7, Defense: 10, MaxAP: 5, Crew: Waiting}
}

func signatureFoe(id, name, kind string, at Point, hp, defense, ap int) Actor {
	return Actor{ID: id, Name: name, Kind: kind, Team: Foes, At: at,
		HP: hp, MaxHP: hp, Defense: defense, MaxAP: ap}
}

func signatureLayoutFor(id string) (signatureLayout, bool) {
	if id == AmbushSite {
		return roadsideAmbush, true
	}
	for _, layout := range signatureLayouts {
		if layout.ID == id {
			return layout, true
		}
	}
	return signatureLayout{}, false
}

func SignatureSites() []SignatureSite {
	sites := make([]SignatureSite, len(signatureLayouts))
	for i, layout := range signatureLayouts {
		sites[i] = layout.SignatureSite
	}
	return sites
}

func SignatureSiteByID(id string) (SignatureSite, bool) {
	layout, ok := signatureLayoutFor(id)
	return layout.SignatureSite, ok
}
