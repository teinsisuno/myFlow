package context

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
)

// EstimateTokens memperkirakan jumlah token dengan heuristik ceil(chars/4)
// (PRD §5.2 aturan 7).
func EstimateTokens(text string) int {
	n := utf8.RuneCountInString(text)
	return (n + 3) / 4
}

// CanonicalJSON menghasilkan JSON kanonik deterministik mengikuti prinsip JCS
// (RFC 8785): key objek terurut, tanpa whitespace, string escape minimal, dan
// representasi angka deterministik.
func CanonicalJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", apperr.Wrap(apperr.CodeAppInternal, "Data tidak dapat dikanonikalisasi", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return "", apperr.Wrap(apperr.CodeAppInternal, "Data tidak dapat dikanonikalisasi", err)
	}
	var sb strings.Builder
	if err := writeCanonical(&sb, parsed); err != nil {
		return "", err
	}
	return sb.String(), nil
}

func writeCanonical(sb *strings.Builder, v any) error {
	switch val := v.(type) {
	case nil:
		sb.WriteString("null")
	case bool:
		if val {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
	case string:
		writeCanonicalString(sb, val)
	case json.Number:
		return writeCanonicalNumber(sb, string(val))
	case float64:
		return writeCanonicalNumber(sb, strconv.FormatFloat(val, 'g', -1, 64))
	case []any:
		sb.WriteByte('[')
		for i, item := range val {
			if i > 0 {
				sb.WriteByte(',')
			}
			if err := writeCanonical(sb, item); err != nil {
				return err
			}
		}
		sb.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		sb.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				sb.WriteByte(',')
			}
			writeCanonicalString(sb, k)
			sb.WriteByte(':')
			if err := writeCanonical(sb, val[k]); err != nil {
				return err
			}
		}
		sb.WriteByte('}')
	default:
		return apperr.Newf(apperr.CodeAppInternal, "Tipe data tidak didukung untuk canonical JSON: %T", v)
	}
	return nil
}

func writeCanonicalNumber(sb *strings.Builder, s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return apperr.New(apperr.CodeAppInternal, "Angka JSON kosong.")
	}
	isInt := true
	start := 0
	if strings.HasPrefix(s, "-") {
		start = 1
	}
	if start >= len(s) {
		isInt = false
	}
	for i := start; i < len(s) && isInt; i++ {
		if s[i] < '0' || s[i] > '9' {
			isInt = false
		}
	}
	if isInt {
		if s == "-0" {
			s = "0"
		}
		sb.WriteString(s)
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Angka JSON tidak valid.", err)
	}
	out := strconv.FormatFloat(f, 'g', -1, 64)
	sb.WriteString(out)
	return nil
}

func writeCanonicalString(sb *strings.Builder, s string) {
	sb.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			sb.WriteString(`\"`)
		case '\\':
			sb.WriteString(`\\`)
		case '\b':
			sb.WriteString(`\b`)
		case '\f':
			sb.WriteString(`\f`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(sb, `\u%04x`, r)
			} else {
				sb.WriteRune(r)
			}
		}
	}
	sb.WriteByte('"')
}

// HashCanonical menghitung sha256 atas JSON kanonik tanpa field context_hash.
func HashCanonical(c *Context) (string, error) {
	clone := *c
	clone.ContextHash = ""
	clone.Packs = nil
	raw, err := CanonicalJSON(&clone)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(raw))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
