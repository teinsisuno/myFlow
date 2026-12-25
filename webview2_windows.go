//go:build windows

package main

import (
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// webView2ClientGUID adalah GUID EdgeUpdate untuk Microsoft Edge WebView2
// Runtime (sama dengan yang diperiksa installer NSIS wails.webview2runtime).
const webView2ClientGUID = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

// webView2Message adalah pesan yang ditampilkan bila runtime WebView2 tidak
// tersedia (PRD §2.1: aplikasi menampilkan pesan instalasi yang jelas).
const webView2Message = "MyFlow memerlukan Microsoft Edge WebView2 Runtime untuk menampilkan antarmuka.\n\n" +
	"MyFlow requires the Microsoft Edge WebView2 Runtime.\n\n" +
	"Pasang WebView2 Runtime terlebih dahulu (Evergreen Bootstrapper):\n" +
	"https://go.microsoft.com/fwlink/p/?LinkId=2124703\n\n" +
	"Installer MyFlow juga dapat memasang WebView2 Runtime secara otomatis. " +
	"Jalankan ulang aplikasi setelah WebView2 Runtime terpasang."

type regValueReader interface {
	GetStringValue(name string) (string, uint32, error)
}

func webView2PresentIn(open func(key registry.Key, path string, access uint32) (registry.Key, error)) bool {
	paths := []struct {
		key  registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
	}
	for _, p := range paths {
		k, err := open(p.key, p.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		reader := regValueReader(k)
		version, _, verr := reader.GetStringValue("pv")
		_ = k.Close()
		if verr == nil && strings.TrimSpace(version) != "" && strings.TrimSpace(version) != "0.0.0.0" {
			return true
		}
	}
	return false
}

// webView2Present melaporkan apakah WebView2 Runtime terpasang untuk pengguna
// saat ini (per-user atau per-machine).
func webView2Present() bool {
	return webView2PresentIn(func(key registry.Key, path string, access uint32) (registry.Key, error) {
		return registry.OpenKey(key, path, access)
	})
}

// showMissingWebView2Message menampilkan pesan jelas bila WebView2 tidak ada.
func showMissingWebView2Message() {
	text, _ := windows.UTF16PtrFromString(webView2Message)
	caption, _ := windows.UTF16PtrFromString("MyFlow — WebView2 Runtime diperlukan")
	_, _ = windows.MessageBox(0, text, caption, windows.MB_OK|windows.MB_ICONERROR)
}
