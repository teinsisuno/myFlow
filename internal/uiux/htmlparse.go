package uiux

import (
	"sort"
	"strconv"
	"strings"
)

// Parser HTML ringan (tanpa dependensi) untuk dua kebutuhan:
//  1. menyusun daftar node UI (tag ber-data-myflow-id, parent terdekat,
//     class/tailwind, label teks ringkas) dan menyuntikkan key sistem ke
//     elemen tanpa data-myflow-id;
//  2. membuang <base>/<meta http-equiv> dan menyisipkan script bridge saat
//     menyusun dokumen preview kanvas.
//
// Parser ini sengaja toleran terhadap HTML tidak rapi (tidak pernah panic),
// tetapi memperlakukan isi <script>/<style>/<textarea>/<title> sebagai teks
// mentah dan melewati <template>/<noscript>/anak <svg>.

type tokenKind int

const (
	tokText tokenKind = iota
	tokComment
	tokDoctype
	tokStartTag
	tokEndTag
	tokRawText
)

type htmlAttr struct {
	name     string // lowercase
	value    string // sudah di-unescape
	hasValue bool
	start    int // offset awal atribut di sumber
	end      int // offset akhir atribut di sumber
}

type htmlToken struct {
	kind        tokenKind
	start, end  int
	name        string // lowercase untuk start/end tag
	attrs       []htmlAttr
	selfClosing bool
	nameEnd     int // offset tepat setelah nama tag (untuk menyisipkan atribut)
}

var (
	// Elemen raw text HTML (isi diperlakukan sebagai teks, bukan tag) — hanya
	// di luar konten asing (<svg>/<math>) dan bukan <plaintext> (sampai EOF).
	rawTextTags = map[string]bool{
		"script": true, "style": true, "textarea": true, "title": true,
		"xmp": true, "iframe": true, "noembed": true, "noframes": true,
	}
	voidElements    = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}
	excludedElement = map[string]bool{
		"html": true, "head": true, "body": true, "meta": true, "title": true,
		"link": true, "base": true, "style": true, "script": true, "noscript": true,
		"template": true, "source": true, "track": true, "area": true, "param": true,
		"col": true, "colgroup": true, "wbr": true, "xmp": true, "plaintext": true,
		"iframe": true, "noembed": true, "noframes": true,
	}
	skipSubtree = map[string]bool{"template": true, "noscript": true}
)

func isHTMLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isTagNameChar(b byte) bool {
	return isASCIIAlpha(b) || (b >= '0' && b <= '9') || b == '-' || b == ':' || b == '_' || b == '.'
}

func unescapeHTML(value string) string {
	if !strings.Contains(value, "&") {
		return value
	}
	var b strings.Builder
	b.Grow(len(value))
	for i := 0; i < len(value); {
		if value[i] == '&' {
			if semi := strings.IndexByte(value[i:], ';'); semi > 1 && semi <= 12 {
				if rep, ok := decodeEntity(value[i+1 : i+semi]); ok {
					b.WriteString(rep)
					i += semi + 1
					continue
				}
			}
		}
		b.WriteByte(value[i])
		i++
	}
	return b.String()
}

func decodeEntity(entity string) (string, bool) {
	switch strings.ToLower(entity) {
	case "amp":
		return "&", true
	case "lt":
		return "<", true
	case "gt":
		return ">", true
	case "quot":
		return `"`, true
	case "apos":
		return "'", true
	case "nbsp":
		return " ", true
	}
	if len(entity) > 1 && entity[0] == '#' {
		base := 10
		num := entity[1:]
		if len(num) > 1 && (num[0] == 'x' || num[0] == 'X') {
			base = 16
			num = num[1:]
		}
		n, err := strconv.ParseInt(num, base, 32)
		if err != nil || n <= 0 || n > 0x10FFFF {
			return "", false
		}
		return string(rune(n)), true
	}
	return "", false
}

// findRawClose mencari posisi "</name" (case-insensitive) yang diikuti spasi,
// '/', '>', atau akhir teks.
func findRawClose(src string, from int, name string) int {
	needleLen := len(name) + 2
	for p := from; p+needleLen <= len(src); p++ {
		if src[p] != '<' || p+1 >= len(src) || src[p+1] != '/' {
			continue
		}
		if !strings.EqualFold(src[p+2:p+2+len(name)], name) {
			continue
		}
		after := p + needleLen
		if after >= len(src) || isHTMLSpace(src[after]) || src[after] == '>' || src[after] == '/' {
			return p
		}
	}
	return len(src)
}

func scanStartTag(src string, i int) (htmlToken, int) {
	n := len(src)
	j := i + 1
	for j < n && isTagNameChar(src[j]) {
		j++
	}
	name := strings.ToLower(src[i+1 : j])
	tok := htmlToken{kind: tokStartTag, start: i, name: name, nameEnd: j}
	pos := j
	for pos < n {
		for pos < n && isHTMLSpace(src[pos]) {
			pos++
		}
		if pos >= n {
			break
		}
		c := src[pos]
		if c == '>' {
			pos++
			break
		}
		if c == '/' {
			if pos+1 < n && src[pos+1] == '>' {
				tok.selfClosing = true
				pos += 2
				break
			}
			pos++
			continue
		}
		attrStart := pos
		nameStart := pos
		for pos < n && !isHTMLSpace(src[pos]) && src[pos] != '=' && src[pos] != '>' && src[pos] != '/' {
			pos++
		}
		attrName := strings.ToLower(src[nameStart:pos])
		if attrName == "" {
			pos++
			continue
		}
		for pos < n && isHTMLSpace(src[pos]) {
			pos++
		}
		value := ""
		hasValue := false
		if pos < n && src[pos] == '=' {
			pos++
			for pos < n && isHTMLSpace(src[pos]) {
				pos++
			}
			hasValue = true
			if pos < n && (src[pos] == '"' || src[pos] == '\'') {
				quote := src[pos]
				pos++
				valStart := pos
				for pos < n && src[pos] != quote {
					pos++
				}
				value = unescapeHTML(src[valStart:pos])
				if pos < n {
					pos++
				}
			} else {
				valStart := pos
				for pos < n && !isHTMLSpace(src[pos]) && src[pos] != '>' {
					pos++
				}
				value = unescapeHTML(src[valStart:pos])
			}
		}
		tok.attrs = append(tok.attrs, htmlAttr{name: attrName, value: value, hasValue: hasValue, start: attrStart, end: pos})
	}
	tok.end = pos
	return tok, pos
}

// findScriptClose mencari penutup </script> dengan mengikuti state script data
// HTML (escaped/double-escaped) agar `<!--<script>...</script>...` tidak salah
// menutup script di tengah.
func findScriptClose(src string, from int) int {
	const (
		scriptNormal = iota
		scriptEscaped
		scriptDoubleEscaped
	)
	state := scriptNormal
	isDelim := func(pos int) bool {
		return pos >= len(src) || isHTMLSpace(src[pos]) || src[pos] == '>' || src[pos] == '/'
	}
	for p := from; p < len(src); p++ {
		if src[p] != '<' {
			if src[p] == '-' && state != scriptNormal && p+2 < len(src) && src[p+1] == '-' && src[p+2] == '>' {
				if state == scriptDoubleEscaped {
					state = scriptEscaped
				} else {
					state = scriptNormal
				}
				p += 2
			}
			continue
		}
		if p+3 < len(src) && src[p:p+4] == "<!--" && state == scriptNormal {
			state = scriptEscaped
			p += 3
			continue
		}
		if p+1 < len(src) && src[p+1] == '/' && p+2+6 <= len(src) && strings.EqualFold(src[p+2:p+8], "script") && isDelim(p+8) {
			if state == scriptDoubleEscaped {
				state = scriptEscaped
				p += 7
				continue
			}
			return p
		}
		if p+1 < len(src) && src[p+1] != '/' && p+1+6 <= len(src) && strings.EqualFold(src[p+1:p+7], "script") && isDelim(p+7) {
			if state == scriptEscaped {
				state = scriptDoubleEscaped
			}
			p += 6
			continue
		}
	}
	return len(src)
}

func isCommentShortEmpty(src string, i int) int {
	// <!--> dan <!---> adalah komentar kosong menurut spesifikasi HTML.
	if i+4 < len(src) && src[i+4] == '>' {
		return i + 5
	}
	if i+5 < len(src) && src[i+4] == '-' && src[i+5] == '>' {
		return i + 6
	}
	return 0
}

// tokenizeHTML memecah HTML menjadi token dengan offset byte di sumber.
func tokenizeHTML(src string) []htmlToken {
	toks := make([]htmlToken, 0, 64)
	n := len(src)
	foreignDepth := 0
	for i := 0; i < n; {
		if src[i] != '<' {
			j := strings.IndexByte(src[i:], '<')
			if j < 0 {
				j = n - i
			}
			toks = append(toks, htmlToken{kind: tokText, start: i, end: i + j})
			i += j
			continue
		}
		if i+3 < n && src[i:i+4] == "<!--" {
			end := n
			if short := isCommentShortEmpty(src, i); short > 0 {
				end = short
			} else {
				a := strings.Index(src[i+4:], "-->")
				b := strings.Index(src[i+4:], "--!>")
				switch {
				case a >= 0 && (b < 0 || a <= b):
					end = i + 4 + a + 3
				case b >= 0:
					end = i + 4 + b + 4
				}
			}
			toks = append(toks, htmlToken{kind: tokComment, start: i, end: end})
			i = end
			continue
		}
		if i+1 < n && (src[i+1] == '!' || src[i+1] == '?') {
			end := n
			if idx := strings.IndexByte(src[i:], '>'); idx >= 0 {
				end = i + idx + 1
			}
			toks = append(toks, htmlToken{kind: tokDoctype, start: i, end: end})
			i = end
			continue
		}
		if i+1 < n && src[i+1] == '/' {
			if i+2 < n && isASCIIAlpha(src[i+2]) {
				j := i + 2
				for j < n && isTagNameChar(src[j]) {
					j++
				}
				name := strings.ToLower(src[i+2 : j])
				end := n
				if idx := strings.IndexByte(src[j:], '>'); idx >= 0 {
					end = j + idx + 1
				}
				toks = append(toks, htmlToken{kind: tokEndTag, start: i, end: end, name: name})
				if (name == "svg" || name == "math") && foreignDepth > 0 {
					foreignDepth--
				}
				i = end
				continue
			}
			toks = append(toks, htmlToken{kind: tokText, start: i, end: i + 1})
			i++
			continue
		}
		if i+1 < n && isASCIIAlpha(src[i+1]) {
			tok, next := scanStartTag(src, i)
			toks = append(toks, tok)
			i = next
			// Di dalam konten asing (<svg>/<math>), browser mem-parse elemen
			// secara berbeda; jangan perlakukan raw text seperti di HTML biasa.
			if foreignDepth == 0 && !tok.selfClosing {
				if tok.name == "plaintext" {
					if i < n {
						toks = append(toks, htmlToken{kind: tokRawText, start: i, end: n})
					}
					return toks
				}
				if rawTextTags[tok.name] {
					closeAt := findRawClose(src, i, tok.name)
					if tok.name == "script" {
						closeAt = findScriptClose(src, i)
					}
					if closeAt > i {
						toks = append(toks, htmlToken{kind: tokRawText, start: i, end: closeAt})
					}
					i = closeAt
				}
			}
			if (tok.name == "svg" || tok.name == "math") && !tok.selfClosing {
				foreignDepth++
			}
			continue
		}
		toks = append(toks, htmlToken{kind: tokText, start: i, end: i + 1})
		i++
	}
	return toks
}

// scanNodeKeyAttrs mengumpulkan semua nilai data-myflow-id non-kosong dari
// seluruh start tag (termasuk di dalam <svg>/<template>/<noscript>) untuk
// validasi format/duplikat/asing dan menghindari alokasi key sistem yang
// bertabrakan dengan atribut yang tetap ada di DOM.
func scanNodeKeyAttrs(src string) []string {
	keys := make([]string, 0)
	for _, tok := range tokenizeHTML(src) {
		if tok.kind != tokStartTag {
			continue
		}
		for _, a := range tok.attrs {
			if a.name == "data-myflow-id" {
				if k := strings.TrimSpace(a.value); k != "" {
					keys = append(keys, k)
				}
				break
			}
		}
	}
	return keys
}

// scannedElement adalah satu elemen node UI yang ditemukan di body HTML.
type scannedElement struct {
	Key             string
	HasKeyAttr      bool
	Tag             string
	Parent          int // index elemen induk terdekat ber-key, -1 bila root
	Classes         string
	TailwindClasses string
	Label           string
	InsertPos       int // offset setelah nama tag (bila atribut belum ada)
	KeyAttrStart    int // -1 bila atribut data-myflow-id tidak ada
	KeyAttrEnd      int
}

type parseFrame struct {
	tag          string
	nodeIdx      int
	countsAsSkip bool
}

func collapseWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

func normalizeClasses(value string) string {
	return truncateRunes(collapseWhitespace(value), maxClassesLen)
}

func isTailwindToken(tok string) bool {
	if !strings.ContainsAny(tok, "-:") {
		return false
	}
	for _, r := range tok {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		switch r {
		case '-', '_', ':', '[', ']', '/', '.', '#', '%', '!', '(', ')', '+', ',':
			continue
		default:
			return false
		}
	}
	return true
}

// tailwindOf memakai atribut data-mf-tailwind bila ada; selain itu token class
// yang memuat '-' atau ':' dianggap utilitas Tailwind (heuristik ringan).
func tailwindOf(attrs []htmlAttr, classes string) string {
	for _, a := range attrs {
		if a.name == "data-mf-tailwind" {
			if v := collapseWhitespace(a.value); v != "" {
				return truncateRunes(v, maxTailwindLen)
			}
		}
	}
	var out []string
	for _, tok := range strings.Fields(classes) {
		if isTailwindToken(tok) {
			out = append(out, tok)
		}
	}
	return truncateRunes(strings.Join(out, " "), maxTailwindLen)
}

func fallbackLabel(attrs []htmlAttr) string {
	for _, name := range []string{"aria-label", "placeholder", "alt", "title", "name", "value"} {
		for _, a := range attrs {
			if a.name == name {
				if v := collapseWhitespace(a.value); v != "" {
					return truncateRunes(v, maxLabelLen)
				}
			}
		}
	}
	return ""
}

// scanElements memindai elemen node UI halaman (urutan dokumen). Semua elemen
// non-metadata dianggap konten body seperti parser HTML browser (elemen di
// dalam <head>, di antara </head> dan <body>, atau setelah </body> tetap
// dipindahkan browser ke body); anak <svg>/<math>, <template>, dan <noscript>
// dilewati, begitu pula konten raw text (script/style/xmp/plaintext/...).
func scanElements(src string) []scannedElement {
	toks := tokenizeHTML(src)

	var (
		elements     []scannedElement
		texts        []strings.Builder
		fallbacks    []string
		stack        []parseFrame
		foreignDepth int
		skipIn       int
	)
	for _, tok := range toks {
		switch tok.kind {
		case tokText, tokRawText:
			if len(stack) > 0 && stack[len(stack)-1].nodeIdx >= 0 {
				idx := stack[len(stack)-1].nodeIdx
				texts[idx].WriteString(src[tok.start:tok.end])
			}
		case tokStartTag:
			name := tok.name
			isVoid := voidElements[name] || tok.selfClosing
			skipped := skipIn > 0
			nodeWorthy := !skipped && !excludedElement[name] && foreignDepth == 0

			frame := parseFrame{tag: name, nodeIdx: -1}
			if nodeWorthy {
				parent := -1
				for k := len(stack) - 1; k >= 0; k-- {
					if stack[k].nodeIdx >= 0 {
						parent = stack[k].nodeIdx
						break
					}
				}
				el := scannedElement{
					Tag:          name,
					Parent:       parent,
					InsertPos:    tok.nameEnd,
					KeyAttrStart: -1,
					KeyAttrEnd:   -1,
				}
				var classes string
				for _, a := range tok.attrs {
					switch a.name {
					case "data-myflow-id":
						el.HasKeyAttr = true
						el.Key = strings.TrimSpace(a.value)
						el.KeyAttrStart = a.start
						el.KeyAttrEnd = a.end
					case "class":
						if classes == "" {
							classes = a.value
						}
					}
				}
				el.Classes = normalizeClasses(classes)
				el.TailwindClasses = tailwindOf(tok.attrs, el.Classes)
				fallback := fallbackLabel(tok.attrs)
				idx := len(elements)
				elements = append(elements, el)
				texts = append(texts, strings.Builder{})
				fallbacks = append(fallbacks, fallback)
				frame.nodeIdx = idx
			}

			if !isVoid {
				if skipSubtree[name] && !skipped {
					frame.countsAsSkip = true
				}
				if frame.countsAsSkip {
					skipIn++
				}
				stack = append(stack, frame)
			}
			if (name == "svg" || name == "math") && !isVoid {
				foreignDepth++
			}
		case tokEndTag:
			// Cari frame terdekat dengan tag yang sama; buang frame di atasnya
			// (menangani tag tidak ditutup dengan rapi).
			match := -1
			for k := len(stack) - 1; k >= 0; k-- {
				if stack[k].tag == tok.name {
					match = k
					break
				}
			}
			if match < 0 {
				continue
			}
			for k := len(stack) - 1; k >= match; k-- {
				if stack[k].countsAsSkip {
					skipIn--
				}
				if stack[k].tag == "svg" || stack[k].tag == "math" {
					foreignDepth--
				}
			}
			stack = stack[:match]
		}
	}

	for i := range elements {
		label := collapseWhitespace(texts[i].String())
		if label == "" {
			label = fallbacks[i]
		}
		elements[i].Label = truncateRunes(label, maxLabelLen)
	}
	return elements
}

// rewriteHTMLElements menyuntikkan atribut data-myflow-id (mengganti atribut
// kosong bila ada) sesuai peta newKeys[indexElemen] → key.
func rewriteHTMLElements(src string, elements []scannedElement, newKeys map[int]string) string {
	if len(newKeys) == 0 {
		return src
	}
	type edit struct {
		start, end int
		text       string
	}
	edits := make([]edit, 0, len(newKeys))
	for idx := range elements {
		key, ok := newKeys[idx]
		if !ok || key == "" {
			continue
		}
		attr := `data-myflow-id="` + escapeAttr(key) + `"`
		if elements[idx].KeyAttrStart >= 0 {
			edits = append(edits, edit{start: elements[idx].KeyAttrStart, end: elements[idx].KeyAttrEnd, text: attr})
		} else {
			pos := elements[idx].InsertPos
			edits = append(edits, edit{start: pos, end: pos, text: " " + attr})
		}
	}
	if len(edits) == 0 {
		return src
	}
	sort.SliceStable(edits, func(a, b int) bool { return edits[a].start < edits[b].start })
	var b strings.Builder
	b.Grow(len(src) + len(edits)*24)
	last := 0
	for _, ed := range edits {
		if ed.start < last {
			continue
		}
		b.WriteString(src[last:ed.start])
		b.WriteString(ed.text)
		last = ed.end
	}
	b.WriteString(src[last:])
	return b.String()
}

func escapeAttr(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return replacer.Replace(value)
}
