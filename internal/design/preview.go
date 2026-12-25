package design

import (
	"context"
	"fmt"
	"strings"
)

// previewBaseCSS berisi layout galeri & reset; token proyek menjadi CSS
// variable di :root.
const previewBaseCSS = `*,*::before,*::after{box-sizing:border-box}
body{margin:0;padding:16px;background:var(--color-background,#f8fafc);color:var(--color-text,#0f172a);font-family:var(--font-sans,system-ui,sans-serif);font-size:var(--font-size-base,14px)}
.mf-gallery{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:16px}
.mf-preview-item{min-width:0;border:1px solid var(--color-border,#e2e8f0);border-radius:var(--radius-md,8px);background:var(--color-surface,#ffffff);padding:12px}
.mf-preview-label{margin:0 0 8px;font-size:11px;font-weight:600;color:var(--color-muted,#64748b);word-break:break-word}
.mf-preview-stage{min-width:0}
.mf-preview-stage button,.mf-preview-stage input,.mf-preview-stage select,.mf-preview-stage textarea{font:inherit}
[data-myflow-id]{cursor:crosshair}
`

// previewBridgeScript adalah protokol postMessage §7.3 di dalam iframe sandbox:
// mengirim ready, inspect saat elemen ber-data-myflow-id diklik (mode inspect,
// aksi default dicegah), serta console/error dari dalam frame.
const previewBridgeScript = `(function () {
  var SOURCE = 'myflow-canvas';
  function send(type, payload) {
    try { parent.postMessage({ source: SOURCE, type: type, payload: payload }, '*'); } catch (e) {}
  }
  document.addEventListener('click', function (ev) {
    var target = ev.target;
    var el = target && target.closest ? target.closest('[data-myflow-id]') : null;
    if (!el) { return; }
    ev.preventDefault();
    var tokenEl = (target.closest && target.closest('[data-mf-token]')) || el;
    send('inspect', {
      id: el.getAttribute('data-myflow-id') || '',
      tag: target.tagName ? String(target.tagName).toLowerCase() : '',
      classes: target.getAttribute ? (target.getAttribute('class') || '') : '',
      tailwind: el.getAttribute('data-mf-tailwind') || '',
      tokens: tokenEl.getAttribute('data-mf-token') || '',
      x: typeof ev.clientX === 'number' ? ev.clientX : 0,
      y: typeof ev.clientY === 'number' ? ev.clientY : 0
    });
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
  send('ready', { items: document.querySelectorAll('[data-myflow-id]').length });
})();`

func escapeHTML(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return replacer.Replace(value)
}

// cssVarName mengubah token_key menjadi nama CSS custom property yang aman
// (hanya huruf kecil, angka, '-', '_'; titik menjadi '-').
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
// CSS atau menyisipkan deklarasi/tag berbahaya.
func cssValueForVariable(value string) string {
	replacer := strings.NewReplacer("<", `\3c `, ">", `\3e `, "{", " ", "}", " ", ";", " ")
	return strings.TrimSpace(replacer.Replace(value))
}

// sanitizeCSSText meng-escape CSS yang ditulis ke dalam elemen <style> agar
// tidak dapat menutup tag style atau menyisipkan markup.
func sanitizeCSSText(css string) string {
	replacer := strings.NewReplacer("<", `\3c `, ">", `\3e `)
	return replacer.Replace(css)
}

func previewItemHTML(key, name, tailwind, tokens, innerHTML string) string {
	return fmt.Sprintf(`<section class="mf-preview-item" data-myflow-id="%s" data-mf-tailwind="%s" data-mf-token="%s" aria-label="%s">
<p class="mf-preview-label">%s</p>
<div class="mf-preview-stage">%s</div>
</section>
`, escapeHTML(key), escapeHTML(tailwind), escapeHTML(tokens), escapeHTML(name), escapeHTML(name), innerHTML)
}

// PreviewHTML menghasilkan dokumen HTML galeri Design System siap dipakai
// sebagai srcdoc iframe sandbox. filterKey kosong = semua komponen; selain itu
// hanya builtin/komponen proyek dengan key tsb. Semua nilai teks/atribut
// di-escape; token menjadi CSS variable; HTML template komponen dirender di
// dalam sandbox tanpa akses runtime.
func (s *Service) PreviewHTML(ctx context.Context, projectID, filterKey string) (string, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return "", err
	}
	if err := s.EnsureDefaultTokens(ctx, projectID); err != nil {
		return "", err
	}
	tokens, err := s.ListTokens(ctx, projectID)
	if err != nil {
		return "", err
	}
	components, err := s.ListComponents(ctx, projectID)
	if err != nil {
		return "", err
	}
	filterKey = strings.TrimSpace(filterKey)

	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"id\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-src 'none'; object-src 'none'; font-src 'none'\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>MyFlow Design System Preview</title>\n<style>\n:root{\n")
	for _, tok := range tokens {
		fmt.Fprintf(&b, "  %s: %s;\n", cssVarName(tok.TokenKey), cssValueForVariable(tok.Value))
	}
	b.WriteString("}\n")
	b.WriteString(previewBaseCSS)

	var items strings.Builder
	var styles strings.Builder
	for _, def := range builtinDefs() {
		if filterKey != "" && filterKey != def.Key {
			continue
		}
		items.WriteString(previewItemHTML(def.Key, def.Name, def.TailwindClasses, strings.Join(def.Tokens, " "), def.html))
		styles.WriteString(sanitizeCSSText(def.css))
		styles.WriteString("\n")
	}
	for _, comp := range components {
		if filterKey != "" && filterKey != comp.ComponentKey {
			continue
		}
		items.WriteString(previewItemHTML(comp.ComponentKey, comp.Name, comp.TailwindClasses, "", comp.HTMLTemplate))
		if strings.TrimSpace(comp.CSS) != "" {
			styles.WriteString(sanitizeCSSText(comp.CSS))
			styles.WriteString("\n")
		}
	}
	b.WriteString(styles.String())
	b.WriteString("</style>\n</head>\n<body>\n<main class=\"mf-gallery\" data-gallery>\n")
	b.WriteString(items.String())
	b.WriteString("</main>\n<script>\n")
	b.WriteString(previewBridgeScript)
	b.WriteString("\n</script>\n</body>\n</html>\n")
	return b.String(), nil
}
