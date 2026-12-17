package saga

// RestoreReadTargets restores scoped target-name functions after decoding a
// derived read projection. Functions themselves never appear in binary images.
func (d *Saga) RestoreReadTargets() {
	if d == nil {
		return
	}
	for _, r := range d.Reviews {
		if r.Deck != nil {
			targets := reviewDeckTargets(d.Manifest.ID, r.ID)
			r.Deck.targets = &targets
		}
	}
	for _, p := range d.Plans {
		if p.Deck != nil {
			targets := planDeckTargets(d.Manifest.ID, p.ID)
			p.Deck.targets = &targets
		}
	}
}
