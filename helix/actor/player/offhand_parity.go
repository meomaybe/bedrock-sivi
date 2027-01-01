package player

// swapOffhand handles Bedrock 1.26.70's swap input (F / controller X / touch swap): the
// selected hotbar item and the off-hand item trade places. With the Off-hand Parity
// experiment enabled, any unlocked item may enter the off-hand; without it, only items the
// off-hand accepts (or an empty main hand) swap. Clients may send one press both as the
// PlayerAuthInput SwapOffhand flag and as the PlayerAction SwapOffhand action, so a second
// swap within two ticks of one is taken as the same press and ignored. Runs: the player's
// region.
func (p *Player) swapOffhand() {
	inv := &p.inventory
	if p.entity == nil || p.dead() {
		return
	}
	r := p.entity.Region()
	if r == nil {
		return
	}
	now := r.CurrentTick()
	if p.swapOffhandAt != 0 && now+1-p.swapOffhandAt < 2 {
		return
	}
	p.swapOffhandAt = now + 1
	main := inv.main[inv.held]
	if !p.offhandParity() && !main.Empty() {
		t, _ := p.s.reg.Items.ByName(main.Name)
		if !t.Offhand {
			// The client may have predicted the swap: send both slots back as they are.
			p.sendSlot(int(inv.held))
			p.sendOffhand()
			p.flush()
			return
		}
	}
	if lockedInSlot(main) || lockedInSlot(inv.offhand[0]) {
		// A locked item stays in its slot: both slots are sent back as they are.
		p.sendSlot(int(inv.held))
		p.sendOffhand()
		p.flush()
		return
	}
	p.stopUsing()
	inv.main[inv.held], inv.offhand[0] = inv.offhand[0], inv.main[inv.held]
	p.sendSlot(int(inv.held))
	p.sendOffhand()
	p.sendEquipment()
	p.flush()
}
