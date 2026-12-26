package context

import "testing"

func TestSecretSourcePathDelegatesToSharedDenylist(t *testing.T) {
	for _, rel := range []string{"secrets/routes.ts", "credentials/main.go", "sub/.git/config", "app/.env"} {
		if !isSecretSourcePath(rel) {
			t.Errorf("isSecretSourcePath(%q) = false, want true", rel)
		}
	}
	if isSecretSourcePath("src/main.ts") {
		t.Error("isSecretSourcePath(src/main.ts) = true, want false")
	}
}
