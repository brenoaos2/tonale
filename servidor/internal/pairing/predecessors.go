package pairing

// Predecessors devolve os aparelhos revogados, de mesmo nome e mais antigos que
// id: pareamentos anteriores que este substitui.
func (p *Pairing) Predecessors(id string) []string {
	devices := p.Devices()
	var out []string
	for _, cur := range devices {
		if cur.ID != id {
			continue
		}
		for _, d := range devices {
			if d.Revoked && d.Name == cur.Name && d.CreatedAt.Before(cur.CreatedAt) {
				out = append(out, d.ID)
			}
		}
	}
	return out
}
