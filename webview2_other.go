//go:build !windows

package main

// Target MyFlow adalah Windows; di platform lain pemeriksaan WebView2 dilewati.
const webView2Message = "MyFlow memerlukan Microsoft Edge WebView2 Runtime (Windows)."

func webView2Present() bool { return true }

func showMissingWebView2Message() {}
