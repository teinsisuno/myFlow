package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/convert"
)

func TestConvertBindingsAuthGuard(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.ConvertGet("x"); err == nil {
		t.Fatal("ConvertGet tanpa auth harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.ConvertStart(convert.StartInput{SourceKind: convert.SourceExisting}); err == nil {
		t.Fatal("ConvertStart tanpa auth harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestConvertStartExistingAndGet(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	dir := filepath.Join(t.TempDir(), "lama")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("halo"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	res, err := app.ConvertStart(convert.StartInput{SourceKind: convert.SourceExisting, Name: "Lama", SourcePath: dir})
	if err != nil {
		t.Fatalf("ConvertStart: %v", err)
	}
	if res.Project.Name != "Lama" || len(res.Conversion.Steps) != 9 {
		t.Fatalf("res = %+v", res)
	}

	var conv convert.Conversion
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		c, gerr := app.ConvertGet(res.Project.ID)
		if gerr == nil {
			conv = c
			if c.Status == convert.StatusReady {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	if conv.Status != convert.StatusReady {
		t.Fatalf("status konversi = %q, want ready (%+v)", conv.Status, conv)
	}
	for _, st := range conv.Steps[2:] {
		if st.Status != convert.StepSkipped || st.ErrorCode != apperr.CodeAIConfig {
			t.Errorf("step %s = %+v, want skipped MF-AI-CONFIG", st.Step, st)
		}
	}
	ptrs, err := app.ConvertPointersList(res.Project.ID, "")
	if err != nil || ptrs == nil || len(ptrs) != 0 {
		t.Fatalf("ConvertPointersList = %#v, err=%v", ptrs, err)
	}
	if _, err := app.ConvertGet("proyek-tidak-ada"); err == nil {
		t.Fatal("ConvertGet proyek tanpa konversi harus error")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := app.ConvertPointersList(res.Project.ID, "modul-asing"); err == nil {
		t.Fatal("module invalid harus error")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func TestConvertStartInvalid(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	target := filepath.Join(t.TempDir(), "x")
	if _, err := app.ConvertStart(convert.StartInput{SourceKind: convert.SourceClone, Name: "Jahat", GitURL: "ext::x", TargetPath: target}); err == nil {
		t.Fatal("URL ext:: harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := app.ConvertStart(convert.StartInput{SourceKind: convert.SourceExisting, Name: "X", SourcePath: filepath.Join(t.TempDir(), "tidak-ada")}); err == nil {
		t.Fatal("folder sumber tidak ada harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
}
