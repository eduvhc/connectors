package mcpserver

import (
	"bytes"
	"encoding/json"
	"math/big"
	"strconv"
	"strings"
)

const maxIntegerText = 64

type integerKind struct {
	bits     int
	unsigned bool
}

func coerceInteger(raw json.RawMessage, kind integerKind) (json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return raw, false
	}
	text := string(trimmed)
	quoted := trimmed[0] == '"'
	if quoted {
		var decoded string
		if err := json.Unmarshal(trimmed, &decoded); err != nil {
			return raw, false
		}
		text = strings.TrimSpace(decoded)
	}
	canonical, ok := parseInteger(text, kind)
	if !ok {
		return raw, false
	}
	if !quoted && canonical == text {
		return raw, false
	}
	return json.RawMessage(canonical), true
}

func parseInteger(text string, kind integerKind) (string, bool) {
	if text == "" || len(text) > maxIntegerText {
		return "", false
	}
	if kind.unsigned {
		if value, err := strconv.ParseUint(text, 10, kind.bits); err == nil {
			return strconv.FormatUint(value, 10), true
		}
	} else if value, err := strconv.ParseInt(text, 10, kind.bits); err == nil {
		return strconv.FormatInt(value, 10), true
	}
	rat, ok := new(big.Rat).SetString(text)
	if !ok || !rat.IsInt() {
		return "", false
	}
	whole := rat.Num().String()
	if kind.unsigned {
		if value, err := strconv.ParseUint(whole, 10, kind.bits); err == nil {
			return strconv.FormatUint(value, 10), true
		}
	} else if value, err := strconv.ParseInt(whole, 10, kind.bits); err == nil {
		return strconv.FormatInt(value, 10), true
	}
	return "", false
}
