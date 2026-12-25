package uiux

import (
	"context"
	"fmt"
	"strings"

	"myflow/internal/db"
)

// Berkas ini menyusun dokumen srcdoc untuk kanvas UI/UX (PRD §7.3):
// CSP ketat, variabel CSS dari design token proyek, HTML halaman tersimpan,
// dan script bridge postMessage yang berperilaku sesuai mode (PREVIEW /
// INSPECT). Mode DEBUG menyediakan penanda `<!--myflow-canvas-runtime-->` agar
// frontend (lib/canvasRuntime.ts) menyuntikkan runtime error/console/highlight
// sebagai <script> inline. Iframe dirender frontend dengan
// sandbox="allow-scripts" tanpa allow-same-origin sehingga dokumen ini tidak
// punya akses ke runtime Wails.

// previewRuntimeMarker adalah penanda posisi runtime kanvas mode DEBUG; harus
// sama dengan CANVAS_RUNTIME_MARKER di frontend/src/lib/canvasRuntime.ts.
const previewRuntimeMarker = "<!--myflow-canvas-runtime-->"

const previewCSP = "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-src 'none'; object-src 'none'; font-src 'none'"

const pageBridgeScript = `(function () {
  var SOURCE = 'myflow-canvas';
  var MODE = '__MODE__';
  function send(type, payload) {
    try { parent.postMessage({ source: SOURCE, type: type, payload: payload }, '*'); } catch (e) {}
  }
  function closest(target, selector) {
    return target && target.closest ? target.closest(selector) : null;
  }
  function inspectPayload(el, target, ev) {
    return {
      id: el.getAttribute('data-myflow-id') || '',
      tag: target && target.tagName ? String(target.tagName).toLowerCase() : '',
      classes: target && target.getAttribute ? (target.getAttribute('class') || '') : '',
      tailwind: el.getAttribute('data-mf-tailwind') || '',
      tokens: '',
      x: typeof ev.clientX === 'number' ? ev.clientX : 0,
      y: typeof ev.clientY === 'number' ? ev.clientY : 0
    };
  }
  document.addEventListener('click', function (ev) {
    if (MODE === 'inspect') {
      ev.preventDefault();
      ev.stopPropagation();
      var el = closest(ev.target, '[data-myflow-id]');
      if (!el) { return; }
      send('inspect', inspectPayload(el, ev.target, ev));
      return;
    }
    var nav = closest(ev.target, 'a[href],[data-mf-navigate]');
    if (!nav) { return; }
    var raw = nav.getAttribute('data-mf-navigate');
    if (!raw) { raw = nav.getAttribute('href'); }
    if (!raw) { return; }
    raw = String(raw).trim();
    if (!raw || raw === '#' || (raw.charAt(0) === '#' && raw.charAt(1) !== '/')) { return; }
    if (/^(javascript|data|vbscript):/i.test(raw)) { return; }
    ev.preventDefault();
    send('navigate', { target: raw });
  }, true);
  document.addEventListener('submit', function (ev) {
    if (MODE === 'inspect') {
      ev.preventDefault();
      ev.stopPropagation();
      return;
    }
    var form = ev.target;
    var raw = form && form.getAttribute ? (form.getAttribute('data-mf-navigate') || form.getAttribute('action') || '') : '';
    ev.preventDefault();
    raw = String(raw).trim();
    if (!raw || raw === '#' || /^(javascript|data|vbscript):/i.test(raw)) { return; }
    send('navigate', { target: raw });
  }, true);
  window.addEventListener('error', function (e) { send('error', { message: String((e && e.message) || 'error') }); });
  window.addEventListener('unhandledrejection', function (e) { send('error', { message: String((e && e.reason) || 'rejection') }); });
  var origError = console.error;
  console.error = function () {
    var parts = [];
    for (var i = 0; i < arguments.length; i++) { parts.push(String(arguments[i])); }
    send('console', { level: 'error', message: parts.join(' ') });
    return origError.apply(console, arguments);
  };
  send('ready', { mode: MODE, nodes: document.querySelectorAll('[data-myflow-id]').length });
})();`

type previewToken struct {
	key   string
	value string
}

func normalizeMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "":
		return ModePreview, nil
	case ModePreview, ModeInspect, ModeDebug:
		return m, nil
	default:
		return "", errInvalidField("mode", "Mode kanvas tidak valid (preview|inspect|debug).")
	}
}

// cssVarName mengubah token_key menjadi nama CSS custom property yang aman.
func cssVarName(tokenKey string) string {
	var b strings.Builder
	b.WriteString("--")
	for _, r := range strings.ToLower(tokenKey) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_':
			b.WriteRune(r)
		case r == '.':
			b.WriteByte('-')
		}
	}
	name := b.String()
	if name == "--" {
		return "--token"
	}
	return name
}

// cssValueForVariable meng-escape nilai token agar tidak dapat menutup blok
// CSS, membuka komentar, atau menyisipkan tag berbahaya di dokumen preview.
func cssValueForVariable(value string) string {
	replacer := strings.NewReplacer(
		"\\", `\5c `,
		"/*", `/\2a `,
		"*/", `\2a /`,
		"<", `\3c `,
		">", `\3e `,
		"{", " ",
		"}", " ",
		";", " ",
	)
	return strings.TrimSpace(replacer.Replace(value))
}

// stripUnsafePreviewTags membuang semua start tag <meta> dan <base> langsung
// dari sumber HTML (case-insensitive, sadar kutip), termasuk yang berada di
// dalam konteks asing (<svg>/<math>), <template>, atau setelah komentar
// pendek seperti <!--> yang dapat dibaca browser sebagai markup aktif.
// CSP tidak memblokir navigasi meta refresh, jadi tag harus dihapus dari teks.
func stripUnsafePreviewTags(src string) string {
	var b strings.Builder
	n := len(src)
	for i := 0; i < n; {
		if src[i] == '<' && i+1 < n && isASCIIAlpha(src[i+1]) {
			j := i + 1
			for j < n && isTagNameChar(src[j]) {
				j++
			}
			name := strings.ToLower(src[i+1 : j])
			if name == "meta" || name == "base" {
				k := j
				var quote byte
				for k < n {
					c := src[k]
					if quote != 0 {
						if c == quote {
							quote = 0
						}
					} else if c == '"' || c == '\'' {
						quote = c
					} else if c == '>' {
						k++
						break
					}
					k++
				}
				i = k
				continue
			}
		}
		b.WriteByte(src[i])
		i++
	}
	return b.String()
}

func bridgeScript(mode string) string {
	return strings.ReplaceAll(pageBridgeScript, "__MODE__", mode)
}

func hasHTTPEquiv(attrs []htmlAttr) bool {
	for _, a := range attrs {
		if a.name == "http-equiv" {
			return true
		}
	}
	return false
}

// buildPreviewDocument menyusun dokumen srcdoc kanvas dari HTML tersimpan.
func buildPreviewDocument(pageHTML string, tokens []previewToken, mode string) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n")
	b.WriteString("<meta charset=\"utf-8\">\n")
	b.WriteString("<meta http-equiv=\"Content-Security-Policy\" content=\"" + previewCSP + "\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<style>\n:root{\n")
	for _, t := range tokens {
		fmt.Fprintf(&b, "  %s: %s;\n", cssVarName(t.key), cssValueForVariable(t.value))
	}
	b.WriteString("}\n</style>\n")

	// Buang doctype ganda, <base>, dan <meta> milik halaman agar tidak
	// melonggarkan CSP / mengalihkan URL relatif / navigasi meta refresh.
	sanitized := stripUnsafePreviewTags(pageHTML)
	var pagePart strings.Builder
	bodyClose := -1
	skipDepth := 0
	inertTag := func(name string) bool {
		return name == "template" || name == "noscript" || name == "svg" || name == "math"
	}
	for _, tok := range tokenizeHTML(sanitized) {
		switch tok.kind {
		case tokDoctype:
			continue
		case tokStartTag:
			if tok.name == "base" {
				continue
			}
			if tok.name == "meta" && hasHTTPEquiv(tok.attrs) {
				continue
			}
			if inertTag(tok.name) && !tok.selfClosing {
				skipDepth++
			}
		case tokEndTag:
			if inertTag(tok.name) && skipDepth > 0 {
				skipDepth--
			}
			if tok.name == "body" && skipDepth == 0 {
				bodyClose = pagePart.Len()
			}
		}
		pagePart.WriteString(sanitized[tok.start:tok.end])
	}
	part := pagePart.String()
	if mode == ModeDebug {
		// Runtime debug/highlight disuntikkan frontend di posisi penanda ini
		// (sebelum konten halaman agar handler error terpasang lebih awal).
		b.WriteString(previewRuntimeMarker + "\n")
		b.WriteString(part)
		return b.String()
	}
	script := "<script>\n" + bridgeScript(mode) + "\n</script>\n"
	if bodyClose >= 0 {
		b.WriteString(part[:bodyClose])
		b.WriteString(script)
		b.WriteString(part[bodyClose:])
	} else {
		b.WriteString(part)
		b.WriteString(script)
	}
	return b.String()
}

func (s *Service) previewTokens(ctx context.Context, projectID string) ([]previewToken, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT token_key, value FROM design_tokens WHERE project_id = ? ORDER BY token_key ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]previewToken, 0)
	for rows.Next() {
		var t previewToken
		if err := rows.Scan(&t.key, &t.value); err != nil {
			return nil, db.MapError(err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}

// PreviewHTML mengembalikan dokumen HTML lengkap siap dipakai sebagai srcdoc
// iframe sandbox untuk halaman pada mode PREVIEW atau INSPECT.
func (s *Service) PreviewHTML(ctx context.Context, projectID, pageID, mode string) (string, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return "", err
	}
	m, err := normalizeMode(mode)
	if err != nil {
		return "", err
	}
	page, err := getPageRow(ctx, s.db, projectID, pageID)
	if err != nil {
		return "", err
	}
	tokens, err := s.previewTokens(ctx, projectID)
	if err != nil {
		return "", err
	}
	return buildPreviewDocument(page.HTML, tokens, m), nil
}

// PreviewSourceHTML membangun dokumen preview sandbox dari HTML sumber yang
// belum disimpan (dipakai preview usulan AI sebelum disetujui). Tidak membaca
// atau mengubah halaman tersimpan; CSP & token proyek tetap diterapkan.
func (s *Service) PreviewSourceHTML(ctx context.Context, projectID, sourceHTML, mode string) (string, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return "", err
	}
	m, err := normalizeMode(mode)
	if err != nil {
		return "", err
	}
	if len(sourceHTML) > maxHTMLLen {
		return "", errInvalidField("html", "HTML terlalu besar (maksimal 512 KiB).")
	}
	tokens, err := s.previewTokens(ctx, projectID)
	if err != nil {
		return "", err
	}
	return buildPreviewDocument(sourceHTML, tokens, m), nil
}
