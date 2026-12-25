package main

import (
	"runtime"
	"strings"
	"testing"
)

func TestWebView2MessageClearAndActionable(t *testing.T) {
	for _, want := range []string{"WebView2", "https://go.microsoft.com/fwlink/p/?LinkId=2124703", "Evergreen"} {
		if !strings.Contains(webView2Message, want) {
			t.Errorf("pesan WebView2 tidak memuat %q", want)
		}
	}
}

func TestWebView2PresentOnDevMachine(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("pemeriksaan registry hanya Windows")
	}
	if !webView2Present() {
		t.Skip("WebView2 Runtime tidak terpasang di mesin ini — pesan error akan ditampilkan")
	}
}
