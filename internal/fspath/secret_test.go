package fspath

import "testing"

func TestIsSecretPath(t *testing.T) {
	denied := []string{
		".env", "app/.env.local", "keys/server.pem", "deploy.key", "aws/credentials",
		"config/secrets.json", ".git/config", "sub/.git/config", "mycredential.txt",
		"secrets/routes.ts", "credentials/main.go", "service-account-prod.json",
		"app/secrets/nested/deep.ts", ".npmrc", "certs/a.p12", "id_rsa",
	}
	for _, p := range denied {
		if !IsSecretPath(p) {
			t.Errorf("IsSecretPath(%q) = false, want true", p)
		}
	}
	allowed := []string{"src/main.ts", "README.md", "go.mod", "env.example", "src/env.ts"}
	for _, p := range allowed {
		if IsSecretPath(p) {
			t.Errorf("IsSecretPath(%q) = true, want false", p)
		}
	}
}
