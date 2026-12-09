package armybattle

type Assault struct {
	Weakened  bool  `json:"gate_damaged,omitempty"`
	Gate      Point `json:"gate"`
	Square    Point `json:"town_square"`
	Opened    bool  `json:"gate_open"`
	Held      bool  `json:"square_held_at_end_of_attack"`
	Withdrawn bool  `json:"garrison_withdrawn"`
}

const OpenGate Action = "open_gate"

func (s *State) PrepareAssault() {
	s.Assault = &Assault{Gate: Point{6, 4}, Square: Point{9, 4}}
	for y := range Height {
		s.Board[y][6] = Tile{Symbol: "#", Blocked: true, Cover: 2}
	}
	s.Board[4][6] = Tile{Symbol: "G", Blocked: true, Cover: 2}
	s.Board[4][9] = Tile{Symbol: "@"}
	s.emit(Event{Text: "Open the gate and hold the town square through one defending activation. The garrison keeps the town if it holds through round twelve."})
}

func (s *State) openGate(p *Piece) error {
	cost := 3
	if s.Assault != nil && s.Assault.Weakened {
		cost = 2
	}
	if s.Assault == nil || s.Assault.Opened || p.Side != Attacker || p.AP < cost || distance(p.At, s.Assault.Gate) > 1 {
		return ErrOrder
	}
	p.AP -= cost
	p.Engaged = true
	s.Assault.Opened = true
	gate := s.Assault.Gate
	s.Board[gate.Y][gate.X] = Tile{Symbol: "/"}
	s.emit(Event{Actor: p.ID, Text: p.Name + " opens the town gate."})
	return nil
}

func (s State) ownsSquare() bool {
	if s.Assault == nil || !s.Assault.Opened {
		return false
	}
	occupied := false
	for _, p := range s.Pieces {
		if p.HP <= 0 || distance(p.At, s.Assault.Square) > 1 {
			continue
		}
		if p.Side == Defender && !s.Assault.Withdrawn {
			return false
		}
		if p.Side == Attacker && p.At == s.Assault.Square {
			occupied = true
		}
	}
	return occupied
}

func (s *State) checkAssaultEnd() {
	if s.Assault == nil {
		return
	}
	if s.Active == Attacker {
		s.Assault.Held = s.ownsSquare()
		return
	}
	if s.Assault.Held && s.ownsSquare() {
		s.Winner = Attacker
		s.emit(Event{Text: "The attackers held the town square through the defending activation."})
		return
	}
	if s.Round >= 12 {
		s.Winner = Defender
		s.emit(Event{Text: "The garrison holds the town at the end of round twelve."})
	}
}
