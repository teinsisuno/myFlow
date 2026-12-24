package uiux

import "testing"

func TestScanElementsSkipsRawMetadataAndHead(t *testing.T) {
	src := `<!doctype html><html><head><title>X</title><style>.a{}</style><script>var x = "<div data-myflow-id=\"fake-head-01\">";</script></head>
<body>
<!-- <div data-myflow-id="fake-comment-01"></div> -->
<DIV CLASS="a  b" Data-Myflow-Id="real-main-01">Halo <b>tebal</b></DIV>
<script>var y = '<span data-myflow-id="fake-script-01">';</script>
<template><p data-myflow-id="fake-tpl-01">x</p></template>
<NOSCRIPT><p data-myflow-id="fake-nos-01">y</p></NOSCRIPT>
<svg viewBox="0 0 10 10"><path d="M0 0"/><circle r="1"/></svg>
</body></html>`

	els := scanElements(src)
	if len(els) != 3 {
		t.Fatalf("jumlah elemen = %d, want 3: %+v", len(els), els)
	}
	div := els[0]
	if div.Key != "real-main-01" || !div.HasKeyAttr || div.Tag != "div" || div.Parent != -1 ||
		div.Classes != "a b" || div.Label != "Halo" {
		t.Errorf("elemen[0] = %+v", div)
	}
	b := els[1]
	if b.Key != "" || b.HasKeyAttr || b.Tag != "b" || b.Parent != 0 || b.Label != "tebal" {
		t.Errorf("elemen[1] = %+v", b)
	}
	svg := els[2]
	if svg.Key != "" || svg.Tag != "svg" || svg.Parent != -1 || svg.Label != "" {
		t.Errorf("elemen[2] = %+v", svg)
	}
}

func TestScanElementsFragmentParentsAndVoid(t *testing.T) {
	src := `<div><img src="a.png" alt="Foto"><p>satu <span>dua</span></p><input placeholder="Nama"></div>`
	els := scanElements(src)
	want := []struct {
		tag, key, label string
		parent          int
	}{
		{"div", "", "", -1},
		{"img", "", "Foto", 0},
		{"p", "", "satu", 0},
		{"span", "", "dua", 2},
		{"input", "", "Nama", 0},
	}
	if len(els) != len(want) {
		t.Fatalf("jumlah elemen = %d, want %d: %+v", len(els), len(want), els)
	}
	for i, w := range want {
		e := els[i]
		if e.Tag != w.tag || e.Key != w.key || e.Label != w.label || e.Parent != w.parent {
			t.Errorf("elemen[%d] = {tag:%q key:%q label:%q parent:%d}, want %+v", i, e.Tag, e.Key, e.Label, e.Parent, w)
		}
	}
}

func TestScanElementsAttributesAndQuotes(t *testing.T) {
	src := `<div data-myflow-id="x-1" class='a "b"' title="1 > 0 &amp; ok">teks</div><p data-myflow-id="">y</p><img src="i">`
	els := scanElements(src)
	if len(els) != 3 {
		t.Fatalf("jumlah elemen = %d, want 3: %+v", len(els), els)
	}
	if els[0].Key != "x-1" || !els[0].HasKeyAttr || els[0].Classes != `a "b"` || els[0].Label != "teks" {
		t.Errorf("elemen[0] = %+v", els[0])
	}
	if els[0].KeyAttrStart < 0 || els[0].KeyAttrEnd <= els[0].KeyAttrStart {
		t.Errorf("span atribut key tidak valid: %d..%d", els[0].KeyAttrStart, els[0].KeyAttrEnd)
	}
	if !els[1].HasKeyAttr || els[1].Key != "" || els[1].KeyAttrStart < 0 {
		t.Errorf("elemen[1] atribut kosong = %+v", els[1])
	}
	if els[2].HasKeyAttr || els[2].KeyAttrStart != -1 || els[2].Key != "" {
		t.Errorf("elemen[2] tanpa atribut = %+v", els[2])
	}
}

func TestRewriteHTMLElementsInjectsKeys(t *testing.T) {
	src := `<div class="a"><p data-myflow-id="">x</p><img src="i"></div>`
	els := scanElements(src)
	if len(els) != 3 {
		t.Fatalf("jumlah elemen = %d, want 3", len(els))
	}
	out := rewriteHTMLElements(src, els, map[int]string{
		0: "page-div-01",
		1: "page-p-01",
		2: "page-img-01",
	})
	want := `<div data-myflow-id="page-div-01" class="a"><p data-myflow-id="page-p-01">x</p><img data-myflow-id="page-img-01" src="i"></div>`
	if out != want {
		t.Errorf("hasil rewrite:\n got: %s\nwant: %s", out, want)
	}
	// Tanpa assignment → HTML tidak berubah.
	if same := rewriteHTMLElements(src, els, nil); same != src {
		t.Errorf("rewrite tanpa assignment mengubah HTML")
	}
}

func TestScanElementsMalformedHTMLDoesNotPanic(t *testing.T) {
	src := `<div><p>a</div><span>b`
	els := scanElements(src)
	if len(els) != 3 {
		t.Fatalf("jumlah elemen = %d, want 3: %+v", len(els), els)
	}
	if els[0].Tag != "div" || els[0].Parent != -1 || els[1].Tag != "p" || els[1].Parent != 0 || els[1].Label != "a" {
		t.Errorf("elemen malformed = %+v", els)
	}
	if els[2].Tag != "span" || els[2].Parent != -1 || els[2].Label != "b" {
		t.Errorf("span setelah </div> harus root: %+v", els[2])
	}
	// "<" yang bukan tag dianggap teks.
	text := scanElements(`<p>1 < 2</p>`)
	if len(text) != 1 || text[0].Label != "1 < 2" {
		t.Errorf("teks dengan < = %+v", text)
	}
	// Elemen tanpa penutup tidak menelan elemen saudara.
	unclosed := scanElements(`<section><h1>Judul</h1><p>Isi`)
	if len(unclosed) != 3 || unclosed[1].Parent != 0 || unclosed[2].Parent != 0 {
		t.Errorf("elemen tanpa penutup = %+v", unclosed)
	}
	// Tag self-closing/void tidak ditelan sebagai induk elemen berikutnya.
	selfClosing := scanElements(`<div><br/><hr/><span/></div>`)
	if len(selfClosing) != 4 || selfClosing[0].Tag != "div" || selfClosing[1].Tag != "br" ||
		selfClosing[2].Tag != "hr" || selfClosing[3].Tag != "span" {
		t.Errorf("self-closing = %+v", selfClosing)
	}
	for _, el := range selfClosing[1:] {
		if el.Parent != 0 {
			t.Errorf("self-closing %s parent = %d, want 0", el.Tag, el.Parent)
		}
	}
}
