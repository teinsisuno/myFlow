//go:build windows

// Package secure menyediakan penyimpanan rahasia menggunakan Windows DPAPI
// (CryptProtectData/CryptUnprotectData, current-user scope).
//
// Digunakan untuk: token sesi aktif (config\session.bin), API key provider AI
// (ai_providers.api_key_enc), dan token MCP/Local API. Nilai terenkripsi hanya
// dapat didekripsi oleh user Windows yang sama di mesin yang sama.
package secure

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	crypt32                = windows.NewLazySystemDLL("crypt32.dll")
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = kernel32.NewProc("LocalFree")
)

// CRYPTPROTECT_UI_FORBIDDEN: jangan tampilkan prompt UI apa pun.
const cryptProtectUIFlag = 0x1

// dataBlob adalah struct DATA_BLOB Windows.
type dataBlob struct {
	cbData uint32
	pbData *byte
}

func newBlob(data []byte) *dataBlob {
	if len(data) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{cbData: uint32(len(data)), pbData: &data[0]}
}

func (b *dataBlob) bytes() []byte {
	if b.cbData == 0 || b.pbData == nil {
		return []byte{}
	}
	out := make([]byte, b.cbData)
	copy(out, unsafe.Slice(b.pbData, int(b.cbData)))
	return out
}

func freeBlob(b *dataBlob) {
	if b != nil && b.pbData != nil {
		_, _, _ = procLocalFree.Call(uintptr(unsafe.Pointer(b.pbData)))
	}
}

// Protect mengenkripsi plain dengan DPAPI (scope user Windows saat ini).
func Protect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, errors.New("secure: data kosong tidak dapat dienkripsi")
	}
	desc, err := windows.UTF16PtrFromString("MyFlow")
	if err != nil {
		return nil, fmt.Errorf("secure: deskripsi DPAPI: %w", err)
	}
	in := newBlob(plain)
	var out dataBlob

	r1, _, callErr := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(in)),
		uintptr(unsafe.Pointer(desc)),
		0, // pOptionalEntropy
		0, // pvReserved
		0, // pPromptStruct
		cryptProtectUIFlag,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(plain)
	runtime.KeepAlive(desc)
	if r1 == 0 {
		return nil, fmt.Errorf("secure: DPAPI Protect gagal: %w", callErr)
	}
	defer freeBlob(&out)

	result := out.bytes()
	if len(result) == 0 {
		return nil, errors.New("secure: DPAPI Protect menghasilkan data kosong")
	}
	return result, nil
}

// Unprotect mendekripsi blob DPAPI hasil Protect.
func Unprotect(blob []byte) ([]byte, error) {
	if len(blob) == 0 {
		return nil, errors.New("secure: data terenkripsi kosong")
	}
	in := newBlob(blob)
	var out dataBlob

	r1, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(in)),
		0, // ppszDataDescr
		0, // pOptionalEntropy
		0, // pvReserved
		0, // pPromptStruct
		cryptProtectUIFlag,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(blob)
	if r1 == 0 {
		return nil, fmt.Errorf("secure: DPAPI Unprotect gagal: %w", callErr)
	}
	defer freeBlob(&out)

	result := out.bytes()
	if len(result) == 0 {
		return nil, errors.New("secure: DPAPI Unprotect menghasilkan data kosong")
	}
	return result, nil
}
