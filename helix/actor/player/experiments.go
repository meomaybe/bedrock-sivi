package player

// Names of the experiments the server knows by name. The names are the keys level.dat keeps in
// its experiments compound and the names the client gets in ExperimentData.
const (
	// ExperimentOffhandParity is 1.26.70's Off-hand Parity: using, placing from and swapping the
	// off-hand. The client does the holding and aiming; the server has to follow the hand the
	// client's transactions name and accept the swap input.
	ExperimentOffhandParity = "offhand_parity"
)

// ExperimentEnabled reports whether the experiment named is enabled in this world's level.dat.
// Runs: anywhere.
func (s *Host) ExperimentEnabled(name string) bool {
	for _, e := range s.level.Experiments {
		if e.Name == name && e.Enabled {
			return true
		}
	}
	return false
}

// offhandParity reports whether the world runs the Off-hand Parity experiment.
func (s *Host) offhandParity() bool { return s.ExperimentEnabled(ExperimentOffhandParity) }

// offhandParity reports whether the world runs the Off-hand Parity experiment.
func (p *Player) offhandParity() bool { return p.s.offhandParity() }
