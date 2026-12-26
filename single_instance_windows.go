//go:build windows && !bindings

package main

import (
	"errors"

	"golang.org/x/sys/windows"
)

// singleInstanceMutexName adalah named mutex global per sesi Windows (PRD §3.2 aturan 14).
const singleInstanceMutexName = `Local\MyFlow.SingleInstance`

// acquireSingleInstance mencoba memegang named mutex. Bila instance lain sudah
// memegangnya, mengembalikan alreadyRunning=true. Kegagalan mutex karena sebab
// lain tidak memblokir aplikasi.
func acquireSingleInstance(name string) (release func(), alreadyRunning bool) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return func() {}, false
	}
	h, err := windows.CreateMutex(nil, false, namePtr)
	if err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			if h != 0 {
				_ = windows.CloseHandle(h)
			}
			return func() {}, true
		}
		return func() {}, false
	}
	return func() { _ = windows.CloseHandle(h) }, false
}

// showAlreadyRunningMessage menampilkan pesan singkat bahwa MyFlow sudah berjalan.
func showAlreadyRunningMessage() {
	text, _ := windows.UTF16PtrFromString("MyFlow sudah berjalan. Hanya satu instance aplikasi yang dapat dibuka.")
	caption, _ := windows.UTF16PtrFromString("MyFlow")
	_, _ = windows.MessageBox(0, text, caption, windows.MB_OK|windows.MB_ICONINFORMATION)
}
