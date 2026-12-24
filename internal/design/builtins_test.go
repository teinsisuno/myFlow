package design

import (
	"regexp"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

var componentKeyPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+){1,6}$`)

func TestBuiltinsCatalog(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	builtins, err := env.svc.ListBuiltins(env.ctx, projectID)
	if err != nil {
		t.Fatalf("ListBuiltins: %v", err)
	}
	wantKeys := []string{
		"ds-button-primary-builtin",
		"ds-button-secondary-builtin",
		"ds-button-danger-builtin",
		"ds-input-default-builtin",
		"ds-card-default-builtin",
		"ds-table-default-builtin",
		"ds-modal-default-builtin",
		"ds-dropdown-default-builtin",
		"ds-navigation-default-builtin",
		"ds-form-default-builtin",
	}
	if len(builtins) != len(wantKeys) {
		t.Fatalf("jumlah builtin = %d, want %d", len(builtins), len(wantKeys))
	}
	seen := map[string]bool{}
	for i, b := range builtins {
		if b.Key != wantKeys[i] {
			t.Errorf("key[%d] = %q, want %q", i, b.Key, wantKeys[i])
		}
		if !componentKeyPattern.MatchString(b.Key) || len(b.Key) > 64 {
			t.Errorf("key %q tidak sesuai format §6", b.Key)
		}
		if b.Name == "" || b.Description == "" || b.Category == "" {
			t.Errorf("builtin %s tidak lengkap: %+v", b.Key, b)
		}
		if !componentCategories[b.Category] {
			t.Errorf("kategori builtin %s = %q", b.Key, b.Category)
		}
		if len(b.Tokens) == 0 || b.Spec.Dimensions == "" || len(b.Spec.States) == 0 || b.Spec.Accessibility == "" {
			t.Errorf("spec/token builtin %s tidak lengkap: %+v", b.Key, b)
		}
		seen[b.Key] = true
	}
	if len(seen) != len(wantKeys) {
		t.Errorf("key builtin duplikat")
	}

	// Definisi internal punya HTML/CSS non-kosong yang memakai variabel token.
	defs := builtinDefs()
	for _, d := range defs {
		if strings.TrimSpace(d.html) == "" || strings.TrimSpace(d.css) == "" {
			t.Errorf("builtin %s tanpa html/css", d.Key)
		}
		if !strings.Contains(d.html, "data-mf-token") {
			t.Errorf("builtin %s html tanpa data-mf-token", d.Key)
		}
		if !strings.Contains(d.css, "var(--") {
			t.Errorf("builtin %s css tidak memakai variabel token", d.Key)
		}
	}

	_, err = env.svc.ListBuiltins(env.ctx, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestCloneBuiltin(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	rec := &recordingIndexer{}
	env.svc.SetIndexer(rec)

	cloned, err := env.svc.CloneBuiltin(env.ctx, projectID, "ds-button-primary-builtin")
	if err != nil {
		t.Fatalf("CloneBuiltin: %v", err)
	}
	if cloned.ComponentKey != "ds-button-primary-001" {
		t.Errorf("ComponentKey = %q, want ds-button-primary-001", cloned.ComponentKey)
	}
	if cloned.Category != "button" || cloned.Version != 1 || cloned.Name != "Button Primary" {
		t.Errorf("cloned = %+v", cloned)
	}
	if !strings.Contains(cloned.HTMLTemplate, "data-mf-token") || cloned.CSS == "" || len(cloned.Spec.States) == 0 {
		t.Errorf("konten salinan tidak lengkap: %+v", cloned)
	}
	if env.auditCount(t, "design.component.clone") != 1 {
		t.Errorf("audit clone = %d, want 1", env.auditCount(t, "design.component.clone"))
	}
	pid, details := env.lastAuditDetails(t, "design.component.clone")
	if pid != projectID || details["builtinKey"] != "ds-button-primary-builtin" || details["componentKey"] != "ds-button-primary-001" {
		t.Errorf("audit clone = pid %q details %v", pid, details)
	}
	if rec.calls[len(rec.calls)-1] != projectID+"|design_component|"+cloned.ID {
		t.Errorf("hook clone tidak dipanggil: %v", rec.calls)
	}
	versions, err := env.svc.ListComponentVersions(env.ctx, projectID, cloned.ID)
	if err != nil || len(versions) != 1 || versions[0].Version != 1 {
		t.Fatalf("versi hasil clone = %+v, %v", versions, err)
	}

	// Salinan kedua mendapat nomor urut berikutnya.
	again, err := env.svc.CloneBuiltin(env.ctx, projectID, "ds-button-primary-builtin")
	if err != nil || again.ComponentKey != "ds-button-primary-002" {
		t.Fatalf("clone kedua = %+v, %v", again, err)
	}

	_, err = env.svc.CloneBuiltin(env.ctx, projectID, "ds-tidak-ada-builtin")
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.CloneBuiltin(env.ctx, "tidak-ada", "ds-button-primary-builtin")
	requireCode(t, err, apperr.CodeDBNotFound)
}
