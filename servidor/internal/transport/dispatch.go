package transport

import (
	"context"
	"sync/atomic"

	"painelpc/servidor/internal/protocol"
)

// dispatch trata uma mensagem pós-autenticação; false encerra a sessão.
func (c *session) dispatch(msg any) bool {
	switch m := msg.(type) {
	case protocol.Ping:
		c.send(protocol.Pong{})
	case protocol.Sub:
		c.subscribe(m)
	case protocol.Unsub:
		c.unsubscribe(m.Topic)
	case protocol.CatalogReq:
		c.catalog(m)
	case protocol.Create:
		c.create(m)
	case protocol.IconReq:
		c.goRun(func() { c.icon(m.ID) })
	case protocol.Run:
		c.goRun(func() { c.run1(m) })
	default: // hello repetido
		c.closeWith(protocol.Err{Code: protocol.CodeDenied, Msg: "mensagem inesperada"})
		c.waitClosed()
		return false
	}
	return true
}

func (c *session) catalog(m protocol.CatalogReq) {
	limit := m.Limit
	if limit <= 0 {
		limit = DefaultPageLimit
	}
	limit = min(limit, maxPageLimit)
	offset := max(m.Offset, 0)
	items, total := c.srv.deps.Actions.Catalog(m.Q, offset, limit)
	c.send(protocol.Catalog{Items: items, Total: total, Offset: offset})
}

func (c *session) create(m protocol.Create) {
	id, pending, err := c.srv.deps.Actions.Create(c.deviceID, m.Item, m.Params)
	switch {
	case err != nil:
		c.send(protocol.Err{Code: protocol.CodeDenied, Msg: err.Error()})
	case pending:
		c.send(protocol.Pending{ID: id})
	default:
		c.send(protocol.Created{ID: id})
	}
}

func (c *session) icon(id string) {
	var png []byte
	if p, ok := c.srv.deps.Actions.(IconProvider); ok {
		png = p.Icon(c.deviceID, id)
	}
	c.send(protocol.Icon{ID: id, PNG: png})
}

func (c *session) run1(m protocol.Run) {
	res := c.srv.deps.Actions.Run(c.ctx, c.deviceID, m.ID, m.Arg, m.Force)
	res.ID = m.ID
	c.send(res)
}

func (c *session) subscribe(m protocol.Sub) {
	c.unsubscribe(m.Topic) // reassinar substitui
	ctx, cancel := context.WithCancel(c.ctx)
	switch m.Topic {
	case protocol.TopicMetrics:
		hz := DefaultHz
		if m.Hz != nil {
			hz = *m.Hz
		}
		c.subs[m.Topic] = cancel
		ch := c.srv.deps.Sampler.Subscribe(c.id+":"+m.Topic, hz)
		c.goRun(func() { c.pumpMetrics(ctx, ch, hz) })
	case protocol.TopicDeck:
		c.subs[m.Topic] = cancel
		c.goRun(func() { c.pumpStates(ctx) })
	default:
		cancel()
		c.send(protocol.Err{Code: protocol.CodeUnavailable, Msg: "tópico desconhecido"})
	}
}

func (c *session) unsubscribe(topic string) {
	cancel, ok := c.subs[topic]
	if !ok {
		return
	}
	cancel()
	delete(c.subs, topic)
	if topic == protocol.TopicMetrics {
		c.srv.deps.Sampler.Unsubscribe(c.id + ":" + topic)
	}
}

func (c *session) stopAllSubs() {
	for topic := range c.subs {
		c.unsubscribe(topic)
	}
}

// pumpMetrics repassa snapshots no máximo à taxa pedida por esta sessão
// (o amostrador roda na maior taxa entre os aparelhos).
func (c *session) pumpMetrics(ctx context.Context, ch <-chan protocol.Metrics, hz float64) {
	hz = max(0.1, hz)
	minGapMs := int64(900 / hz) // 10% de folga contra jitter
	var last atomic.Int64
	last.Store(-1 << 62)
	for {
		select {
		case <-ctx.Done():
			return
		case snap := <-ch:
			if snap.TS-last.Load() < minGapMs {
				continue
			}
			last.Store(snap.TS)
			c.send(snap)
		}
	}
}

func (c *session) pumpStates(ctx context.Context) {
	watch := c.srv.deps.Actions.WatchStates(ctx, c.deviceID)
	c.send(protocol.States{Full: true, Map: c.srv.deps.Actions.States(c.deviceID)})
	for {
		select {
		case <-ctx.Done():
			return
		case delta, ok := <-watch:
			if !ok {
				return
			}
			c.send(protocol.States{Map: delta})
		}
	}
}
