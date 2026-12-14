package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

var (
	// ErrVersion indica `v` ausente ou diferente de Version.
	ErrVersion = errors.New("protocol: versão incompatível")
	// ErrUnknownType indica `t` desconhecido.
	ErrUnknownType = errors.New("protocol: tipo desconhecido")
	// ErrEncode indica mensagem que o servidor não pode enviar.
	ErrEncode = errors.New("protocol: tipo não codificável")
)

type versioned interface{ version() int }

// strict decodifica rejeitando campos desconhecidos e dados após o objeto.
func strict[T any](b []byte) (T, error) {
	var v T
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return v, errors.New("protocol: dados após o objeto JSON")
	}
	return v, nil
}

// clientMsg lê `v` de forma frouxa antes do decode estrito, para que um
// cliente de outra versão (com campos novos) receba ErrVersion.
func clientMsg[T versioned](b []byte) (any, error) {
	var head struct {
		V int `json:"v"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return nil, err
	}
	if head.V != Version {
		return nil, ErrVersion
	}
	return strict[T](b)
}

func peekType(b []byte) (string, error) {
	var e Envelope
	if err := json.Unmarshal(b, &e); err != nil {
		return "", err
	}
	if e.T == "" {
		return "", ErrUnknownType
	}
	return e.T, nil
}

var clientDecoders = map[string]func([]byte) (any, error){
	"hello":   clientMsg[Hello],
	"sub":     clientMsg[Sub],
	"unsub":   clientMsg[Unsub],
	"catalog": clientMsg[CatalogReq],
	"create":  clientMsg[Create],
	"run":     clientMsg[Run],
	"ping":    clientMsg[Ping],
	"icon":    clientMsg[IconReq],
}

func serverMsg[T any](b []byte) (any, error) { return strict[T](b) }

var serverDecoders = map[string]func([]byte) (any, error){
	"welcome":  serverMsg[Welcome],
	"err":      serverMsg[Err],
	"metrics":  serverMsg[Metrics],
	"catalog":  serverMsg[Catalog],
	"created":  serverMsg[Created],
	"pending":  serverMsg[Pending],
	"approved": serverMsg[Approved],
	"rejected": serverMsg[Rejected],
	"states":   serverMsg[States],
	"runres":   serverMsg[RunRes],
	"pong":     serverMsg[Pong],
	"icon":     serverMsg[Icon],
}

func decodeWith(table map[string]func([]byte) (any, error), b []byte) (any, error) {
	t, err := peekType(b)
	if err != nil {
		return nil, err
	}
	fn, ok := table[t]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, t)
	}
	return fn(b)
}

// Decode lê uma mensagem do cliente e devolve a struct concreta (valor).
// Verifica `v` em toda mensagem (ErrVersion) e rejeita campos desconhecidos.
func Decode(b []byte) (any, error) { return decodeWith(clientDecoders, b) }

// DecodeServer lê uma mensagem do servidor (usado por testes e ferramentas).
func DecodeServer(b []byte) (any, error) { return decodeWith(serverDecoders, b) }

// Encode serializa uma mensagem do servidor (valor, não ponteiro), fixando `t`.
func Encode(msg any) ([]byte, error) {
	switch m := msg.(type) {
	case Welcome:
		m.T = "welcome"
		return json.Marshal(m)
	case Err:
		m.T = "err"
		return json.Marshal(m)
	case Metrics:
		m.T = "metrics"
		if m.CPU.PerCore == nil {
			m.CPU.PerCore = []float64{}
		}
		return json.Marshal(m)
	case Catalog:
		m.T = "catalog"
		if m.Items == nil {
			m.Items = []CatalogItem{}
		}
		return json.Marshal(m)
	case States:
		m.T = "states"
		if m.Map == nil {
			m.Map = map[string]State{}
		}
		return json.Marshal(m)
	case RunRes:
		m.T = "runres"
		return json.Marshal(m)
	case Icon:
		m.T = "icon"
		if m.PNG == nil {
			m.PNG = []byte{}
		}
		return json.Marshal(m)
	}
	return encodeSimple(msg)
}

func encodeSimple(msg any) ([]byte, error) {
	switch m := msg.(type) {
	case Created:
		m.T = "created"
		return json.Marshal(m)
	case Pending:
		m.T = "pending"
		return json.Marshal(m)
	case Approved:
		m.T = "approved"
		return json.Marshal(m)
	case Rejected:
		m.T = "rejected"
		return json.Marshal(m)
	case Pong:
		m.T = "pong"
		return json.Marshal(m)
	}
	return nil, fmt.Errorf("%w: %T", ErrEncode, msg)
}
