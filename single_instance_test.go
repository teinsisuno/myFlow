//go:build windows

package main

import (
	"fmt"
	"testing"
	"time"
)

func TestSingleInstanceMutexName(t *testing.T) {
	if singleInstanceMutexName != `Local\MyFlow.SingleInstance` {
		t.Fatalf("nama mutex = %q", singleInstanceMutexName)
	}
}

func TestAcquireSingleInstance(t *testing.T) {
	name := fmt.Sprintf(`Local\MyFlow.Test.%d`, time.Now().UnixNano())

	release1, already1 := acquireSingleInstance(name)
	if already1 {
		t.Fatal("acquire pertama tidak boleh mendeteksi instance lain")
	}
	release2, already2 := acquireSingleInstance(name)
	if !already2 {
		release2()
		release1()
		t.Fatal("acquire kedua harus mendeteksi instance yang sudah berjalan")
	}
	release2()

	release1()
	release3, already3 := acquireSingleInstance(name)
	if already3 {
		t.Fatal("setelah dilepas, acquire harus berhasil lagi")
	}
	release3()
}
