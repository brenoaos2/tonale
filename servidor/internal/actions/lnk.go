package actions

import (
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"unicode/utf16"
)

// Atalho .lnk do Windows ([MS-SHLLINK]): lê só destino local e argumentos, sem COM nem shell.
const (
	lnkHeaderSize   = 0x4C
	lnkFlagIDList   = 0x01
	lnkFlagLinkInfo = 0x02
	lnkFlagName     = 0x04
	lnkFlagRelPath  = 0x08
	lnkFlagWorkDir  = 0x10
	lnkFlagArgs     = 0x20
	lnkFlagIcon     = 0x40
	lnkFlagUnicode  = 0x80
	lnkFlagExpand   = 0x200

	// Bloco extra com o destino escrito com variáveis (%windir%\...).
	lnkEnvBlock     = 0xA0000001
	lnkEnvBlockSize = 0x314
)

var errLnk = errors.New("atalho .lnk inválido")

// lnkInfo é o que se extrai de um atalho.
type lnkInfo struct {
	Target string
	Args   string
}

type lnkReader struct {
	b   []byte
	pos int
	err error
}

func (r *lnkReader) take(n int) []byte {
	if r.err != nil || n < 0 || r.pos+n > len(r.b) {
		r.err = errLnk
		return nil
	}
	s := r.b[r.pos : r.pos+n]
	r.pos += n
	return s
}

func (r *lnkReader) u16() int {
	if s := r.take(2); s != nil {
		return int(binary.LittleEndian.Uint16(s))
	}
	return 0
}

func (r *lnkReader) u32() uint32 {
	if s := r.take(4); s != nil {
		return binary.LittleEndian.Uint32(s)
	}
	return 0
}

// parseLnk extrai destino e argumentos. Atalhos sem caminho local (UWP) dão erro.
func parseLnk(data []byte) (lnkInfo, error) {
	r := &lnkReader{b: data}
	if r.u32() != lnkHeaderSize || len(data) < lnkHeaderSize {
		return lnkInfo{}, errLnk
	}
	r.pos = 0x14
	flags := r.u32()
	r.pos = lnkHeaderSize
	if flags&lnkFlagIDList != 0 {
		n := r.u16()
		r.pos += n
	}
	var info lnkInfo
	if flags&lnkFlagLinkInfo != 0 {
		info.Target = readLinkInfo(r)
	}
	readStringData(r, flags, &info)
	if info.Target == "" && flags&lnkFlagExpand != 0 {
		info.Target = expandWinEnv(readEnvTarget(r), os.LookupEnv)
	}
	if r.err != nil || info.Target == "" {
		return lnkInfo{}, errLnk
	}
	return info, nil
}

// readLinkInfo devolve LocalBasePath + CommonPathSuffix (ANSI).
func readLinkInfo(r *lnkReader) string {
	start := r.pos
	size := int(r.u32())
	r.u32() // header size
	liFlags := r.u32()
	r.u32() // volume id offset
	baseOff := int(r.u32())
	r.u32() // network offset
	suffixOff := int(r.u32())
	if r.err != nil {
		return ""
	}
	end := start + size
	if size < 28 || end > len(r.b) {
		r.err = errLnk
		return ""
	}
	var target string
	if liFlags&1 != 0 && baseOff >= 0 && baseOff < size && suffixOff >= 0 && suffixOff < size {
		target = cString(r.b[:end], start+baseOff) + cString(r.b[:end], start+suffixOff)
	}
	r.pos = end
	return target
}

func cString(b []byte, off int) string {
	if off < 0 || off >= len(b) {
		return ""
	}
	end := off
	for end < len(b) && b[end] != 0 {
		end++
	}
	return string(b[off:end])
}

// readStringData lê os campos de texto na ordem do formato e guarda os argumentos.
func readStringData(r *lnkReader, flags uint32, info *lnkInfo) {
	for _, f := range []uint32{lnkFlagName, lnkFlagRelPath, lnkFlagWorkDir, lnkFlagArgs, lnkFlagIcon} {
		if flags&f == 0 {
			continue
		}
		s := readStringField(r, flags&lnkFlagUnicode != 0)
		if f == lnkFlagArgs {
			info.Args = s
		}
	}
}

func readStringField(r *lnkReader, unicode bool) string {
	n := r.u16()
	if !unicode {
		return string(r.take(n))
	}
	raw := r.take(n * 2)
	u := make([]uint16, 0, n)
	for i := 0; i+1 < len(raw); i += 2 {
		u = append(u, binary.LittleEndian.Uint16(raw[i:]))
	}
	return string(utf16.Decode(u))
}

// readEnvTarget percorre os blocos extras até o do destino com variáveis.
func readEnvTarget(r *lnkReader) string {
	for r.err == nil && r.pos+8 <= len(r.b) {
		size := int(r.u32())
		if size < 8 {
			return ""
		}
		sig := r.u32()
		body := r.take(size - 8)
		if sig == lnkEnvBlock && size == lnkEnvBlockSize && body != nil {
			return utf16Z(body[260:])
		}
	}
	return ""
}

func utf16Z(raw []byte) string {
	var u []uint16
	for i := 0; i+1 < len(raw); i += 2 {
		c := binary.LittleEndian.Uint16(raw[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}

// expandWinEnv troca %VAR% pelo valor; variável desconhecida invalida o caminho.
func expandWinEnv(s string, lookup func(string) (string, bool)) string {
	parts := strings.Split(s, "%")
	if len(parts)%2 == 0 {
		return ""
	}
	for i := 1; i < len(parts); i += 2 {
		v, ok := lookup(parts[i])
		if !ok {
			return ""
		}
		parts[i] = v
	}
	return strings.Join(parts, "")
}

// splitWinArgs separa argumentos de um atalho por espaços respeitando aspas duplas (sem shell).
func splitWinArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote, started := false, false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote, started = !inQuote, true
		case !inQuote && (r == ' ' || r == '\t'):
			if started {
				out = append(out, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if started {
		out = append(out, cur.String())
	}
	return out
}

// lnkToArgv resolve o atalho para argv. Só aceita destino .exe (nada de .bat/.cmd/.ps1, que
// passariam por interpretador).
func lnkToArgv(data []byte) ([]string, error) {
	info, err := parseLnk(data)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(strings.ToLower(info.Target), ".exe") {
		return nil, errLnk
	}
	return append([]string{info.Target}, splitWinArgs(info.Args)...), nil
}
