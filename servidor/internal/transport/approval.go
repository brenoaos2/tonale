package transport

import "painelpc/servidor/internal/protocol"

// pushApproval empurra approved/rejected e o delta de states só às sessões do
// aparelho dono da ação, mesmo sem a aba do deck assinada.
func (s *Server) pushApproval(n ApprovalNotifier, id string) {
	owner, ok := n.Owner(id)
	if !ok {
		return
	}
	st, ok := n.StateOf(id)
	if !ok {
		return
	}
	var decision any
	switch st.Approval {
	case protocol.ApprovalOK:
		decision = protocol.Approved{ID: id}
	case protocol.ApprovalRejected:
		decision = protocol.Rejected{ID: id}
	}
	for _, sess := range s.sessionsOf(owner) {
		if decision != nil {
			sess.send(decision)
		}
		sess.send(protocol.States{Map: map[string]protocol.State{id: st}})
	}
}

func (s *Server) sessionsOf(deviceID string) []*session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*session, 0, len(s.byDev[deviceID]))
	for sess := range s.byDev[deviceID] {
		out = append(out, sess)
	}
	return out
}
