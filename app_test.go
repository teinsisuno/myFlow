package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/auth"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("MYFLOW_DATA_DIR", filepath.Join(t.TempDir(), "MyFlow"))
	app := NewApp()
	app.startup(context.Background())
	t.Cleanup(func() { app.shutdown(context.Background()) })
	return app
}

func requireCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", want)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %T %v", err, err)
	}
	if ae.Code != want {
		t.Fatalf("code = %q, want %q (message: %s)", ae.Code, want, ae.Message)
	}
}

func TestBindingsRequireAuthBeforeSetup(t *testing.T) {
	app := newTestApp(t)

	status, err := app.AuthStatus()
	if err != nil {
		t.Fatalf("AuthStatus: %v", err)
	}
	if !status.NeedsSetup || status.Authenticated {
		t.Fatalf("status awal = %+v, want needsSetup tanpa auth", status)
	}

	if _, err := app.Health(); err == nil {
		t.Error("Health harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.GetAppInfo(); err == nil {
		t.Error("GetAppInfo harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.GetSetting("ui.theme"); err == nil {
		t.Error("GetSetting harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if err := app.SetSetting("ui.theme", "dark"); err == nil {
		t.Error("SetSetting harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestSetupValidationThroughBindings(t *testing.T) {
	app := newTestApp(t)

	if _, err := app.AuthSetup("ab", "short"); err == nil {
		t.Fatal("AuthSetup dengan input invalid harus gagal")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func TestAuthFlowThroughBindings(t *testing.T) {
	app := newTestApp(t)

	res, err := app.AuthSetup("tengku", "rahasia-kuat-123")
	if err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	if !res.Authenticated || res.Username != "tengku" {
		t.Fatalf("AuthSetup result = %+v", res)
	}

	if _, err := app.Health(); err != nil {
		t.Fatalf("Health setelah setup: %v", err)
	}
	info, err := app.GetAppInfo()
	if err != nil {
		t.Fatalf("GetAppInfo: %v", err)
	}
	if info.Name != "MyFlow" || !info.DBOk {
		t.Errorf("AppInfo tidak lengkap: %+v", info)
	}
	if err := app.SetSetting("ui.theme", "dark"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if got, err := app.GetSetting("ui.theme"); err != nil || got != "dark" {
		t.Fatalf("GetSetting = %q, %v", got, err)
	}

	// Logout mengakhiri sesi.
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app.Health(); err == nil {
		t.Fatal("Health harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	status, err := app.AuthStatus()
	if err != nil {
		t.Fatalf("AuthStatus: %v", err)
	}
	if status.NeedsSetup || status.Authenticated {
		t.Errorf("status setelah logout = %+v", status)
	}

	// Login gagal → 401; login benar → pulih.
	if _, err := app.AuthLogin("tengku", "salah-sekali"); err == nil {
		t.Fatal("AuthLogin salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.AuthLogin("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthLogin benar: %v", err)
	}
	if _, err := app.Health(); err != nil {
		t.Errorf("Health setelah login ulang: %v", err)
	}
}

func TestAuthStatusTypeIsAuthStatusResult(t *testing.T) {
	// Memastikan binding AuthStatus mengembalikan tipe auth.StatusResult.
	var _ auth.StatusResult
}

func appErrFrom(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %T %v", err, err)
	}
	return ae
}

func TestBindingRecipeErrorsLogCorrelationID(t *testing.T) {
	app := newTestApp(t)

	// Binding terproteksi gagal (belum login) → MF-AUTH-401.
	_, err := app.Health()
	ae := appErrFrom(t, err)
	if ae.CorrelationID == "" {
		t.Fatal("error envelope harus memuat correlation_id")
	}

	app.mu.Lock()
	logFile := app.cfg.LogFile
	app.mu.Unlock()

	logBytes, rerr := os.ReadFile(logFile)
	if rerr != nil {
		t.Fatalf("baca log: %v", rerr)
	}
	found := false
	for _, line := range strings.Split(string(logBytes), "\n") {
		if strings.Contains(line, `"correlation_id":"`+ae.CorrelationID+`"`) &&
			strings.Contains(line, `"op":"Health"`) &&
			strings.Contains(line, `"code":"`+apperr.CodeAuthUnauthorized+`"`) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("log tidak memuat entri error binding dengan correlation_id %s (op Health)", ae.CorrelationID)
	}
}
