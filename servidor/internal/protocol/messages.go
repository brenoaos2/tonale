// Package protocol define os tipos e a (de)serialização do protocolo v1.
package protocol

// Version é a versão do protocolo. Toda mensagem do cliente a carrega em `v`.
const Version = 3

// Tópicos de assinatura.
const (
	TopicMetrics = "metrics"
	TopicDeck    = "deck"
)

// Códigos de Err.Code.
const (
	CodeVersion     = "version"
	CodeAuth        = "auth"
	CodeRevoked     = "revoked"
	CodeUnavailable = "unavailable"
	CodeDenied      = "denied"
	CodePending     = "pending"
)

// Códigos de RunRes.Code.
const (
	RunDenied      = "denied"
	RunPending     = "pending"
	RunUnavailable = "unavailable"
	RunFailed      = "failed"
)

// Estados de aprovação em State.Approval.
const (
	ApprovalOK       = "ok"
	ApprovalPending  = "pending"
	ApprovalRejected = "rejected"
)

// Envelope só lê o tipo da mensagem.
type Envelope struct {
	T string `json:"t"`
}

// Mensagens do cliente para o servidor. Todas levam V.

type Hello struct {
	T      string `json:"t"`
	V      int    `json:"v"`
	Device string `json:"device"`
	Token  string `json:"token,omitempty"`
	Cred   string `json:"cred,omitempty"`
}

type Sub struct {
	T     string   `json:"t"`
	V     int      `json:"v"`
	Topic string   `json:"topic"`
	Hz    *float64 `json:"hz,omitempty"`
}

type Unsub struct {
	T     string `json:"t"`
	V     int    `json:"v"`
	Topic string `json:"topic"`
}

type CatalogReq struct {
	T      string `json:"t"`
	V      int    `json:"v"`
	Q      string `json:"q,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type Create struct {
	T      string            `json:"t"`
	V      int               `json:"v"`
	Item   string            `json:"item"`
	Params map[string]string `json:"params,omitempty"`
}

type Run struct {
	T     string `json:"t"`
	V     int    `json:"v"`
	ID    string `json:"id"`
	Arg   string `json:"arg,omitempty"`
	Force bool   `json:"force,omitempty"`
}

// IconReq pede o ícone da ação id (cliente → servidor, `t: "icon"`).
type IconReq struct {
	T  string `json:"t"`
	V  int    `json:"v"`
	ID string `json:"id"`
}

type Ping struct {
	T string `json:"t"`
	V int    `json:"v"`
}

func (m Hello) version() int      { return m.V }
func (m Sub) version() int        { return m.V }
func (m Unsub) version() int      { return m.V }
func (m CatalogReq) version() int { return m.V }
func (m Create) version() int     { return m.V }
func (m Run) version() int        { return m.V }
func (m Ping) version() int       { return m.V }
func (m IconReq) version() int    { return m.V }

// Mensagens do servidor para o cliente.

type Welcome struct {
	T           string `json:"t"`
	V           int    `json:"v"`
	Host        string `json:"host"`
	Cred        string `json:"cred,omitempty"`
	ExecAllowed bool   `json:"execAllowed"`
}

type Err struct {
	T    string `json:"t"`
	Code string `json:"code"`
	Msg  string `json:"msg"`
}

type CPU struct {
	Usage   float64   `json:"usage"`
	PerCore []float64 `json:"perCore"`
	TempC   *float64  `json:"tempC"` // null quando indisponível
}

type RAM struct {
	UsedB  uint64 `json:"usedB"`
	TotalB uint64 `json:"totalB"`
}

type GPU struct {
	Usage      float64 `json:"usage"`
	VRAMUsedB  uint64  `json:"vramUsedB"`
	VRAMTotalB uint64  `json:"vramTotalB"`
	TempC      float64 `json:"tempC"`
}

type Disk struct {
	ReadBps  uint64 `json:"readBps"`
	WriteBps uint64 `json:"writeBps"`
}

type Net struct {
	RxBps uint64 `json:"rxBps"`
	TxBps uint64 `json:"txBps"`
}

// Metrics é o snapshot enviado ao tópico metrics. GPU nil = sem GPU.
type Metrics struct {
	T    string `json:"t"`
	TS   int64  `json:"ts"`
	CPU  CPU    `json:"cpu"`
	RAM  RAM    `json:"ram"`
	GPU  *GPU   `json:"gpu,omitempty"`
	Disk Disk   `json:"disk"`
	Net  Net    `json:"net"`
	// Opcionais: ausentes quando o sistema não informa.
	Top   []ProcUse `json:"top,omitempty"`
	WSL   *WSL      `json:"wsl,omitempty"`
	Power *Power    `json:"power,omitempty"`
}

// ProcUse soma os processos de mesmo nome.
type ProcUse struct {
	Name  string  `json:"name"`
	Count int     `json:"count"`
	CPU   float64 `json:"cpu"` // % de todos os núcleos
	Mem   uint64  `json:"mem"`
}

// WSL é a saúde do WSL: state = running, stopped ou hung.
type WSL struct {
	State     string    `json:"state"`
	MemUsed   uint64    `json:"memUsed,omitempty"`
	MemTotal  uint64    `json:"memTotal,omitempty"`
	SwapUsed  uint64    `json:"swapUsed,omitempty"`
	SwapTotal uint64    `json:"swapTotal,omitempty"`
	DiskFree  uint64    `json:"diskFree,omitempty"`
	UptimeS   uint64    `json:"uptimeS,omitempty"`
	Top       []ProcUse `json:"top,omitempty"`
}

// Power é a fonte de energia: tomada, bateria e potência (negativa descarregando).
type Power struct {
	AC      bool     `json:"ac"`
	Battery *int     `json:"battery,omitempty"`
	Watts   *float64 `json:"watts,omitempty"`
}

type CatalogItem struct {
	Item      string `json:"item"`
	Label     string `json:"label"`
	Kind      string `json:"kind"`
	Icon      string `json:"icon"`
	Available bool   `json:"available"`
}

type Catalog struct {
	T      string        `json:"t"`
	Items  []CatalogItem `json:"items"`
	Total  int           `json:"total"`
	Offset int           `json:"offset"`
}

// Icon é a resposta: PNG em base64, vazio se não há ícone.
type Icon struct {
	T   string `json:"t"`
	ID  string `json:"id"`
	PNG []byte `json:"png"`
}

type Created struct {
	T  string `json:"t"`
	ID string `json:"id"`
}

type Pending struct {
	T  string `json:"t"`
	ID string `json:"id"`
}

type Approved struct {
	T  string `json:"t"`
	ID string `json:"id"`
}

type Rejected struct {
	T  string `json:"t"`
	ID string `json:"id"`
}

// State é o estado de um botão do deck.
type State struct {
	Active      bool     `json:"active"`
	Value       *float64 `json:"value,omitempty"`
	Approval    string   `json:"approval"`
	Unavailable bool     `json:"unavailable,omitempty"`
	Front       bool     `json:"front,omitempty"` // app aberto e em primeiro plano
}

// States: Full=true ao assinar deck; depois só deltas.
type States struct {
	T    string           `json:"t"`
	Full bool             `json:"full"`
	Map  map[string]State `json:"map"`
}

type RunRes struct {
	T    string `json:"t"`
	ID   string `json:"id"`
	OK   bool   `json:"ok"`
	Code string `json:"code,omitempty"`
	Msg  string `json:"msg,omitempty"`
}

type Pong struct {
	T string `json:"t"`
}
