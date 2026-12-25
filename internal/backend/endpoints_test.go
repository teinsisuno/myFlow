package backend

import (
	"testing"

	"myflow/internal/apperr"
)

func TestEndpointsCRUDValidationAndLock(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	otherProject := env.createProject(t, "Lain")

	ep, err := env.svc.CreateEndpoint(env.ctx, projectID, EndpointInput{
		Method: "post", Route: "/api/v1/products", Summary: "Buat produk",
		Description: "Membuat produk baru", AuthRulesJSON: `{"type":"bearer"}`,
	})
	if err != nil {
		t.Fatalf("CreateEndpoint: %v", err)
	}
	if ep.ID == "" || ep.Method != "POST" || ep.Route != "/api/v1/products" || ep.Status != StatusDraft || ep.Version != 1 {
		t.Fatalf("endpoint dibuat = %+v", ep)
	}
	if ep.AuthRulesJSON != `{"type":"bearer"}` || ep.Summary != "Buat produk" {
		t.Errorf("field endpoint = %+v", ep)
	}
	if env.auditCount(t, "backend.endpoint.create") != 1 {
		t.Errorf("audit create = %d", env.auditCount(t, "backend.endpoint.create"))
	}

	// Duplikat method+route di proyek sama → konflik; method beda boleh; proyek lain boleh.
	_, err = env.svc.CreateEndpoint(env.ctx, projectID, EndpointInput{Method: "POST", Route: "/api/v1/products"})
	ae := requireCode(t, err, apperr.CodeDBConflict)
	if ae.Details["field"] != "route" {
		t.Errorf("field duplikat = %v", ae.Details["field"])
	}
	if _, err := env.svc.CreateEndpoint(env.ctx, projectID, EndpointInput{Method: "GET", Route: "/api/v1/products"}); err != nil {
		t.Fatalf("method lain route sama harus boleh: %v", err)
	}
	if _, err := env.svc.CreateEndpoint(env.ctx, otherProject, EndpointInput{Method: "POST", Route: "/api/v1/products"}); err != nil {
		t.Fatalf("proyek lain route sama harus boleh: %v", err)
	}

	// Validasi input.
	cases := []struct {
		input EndpointInput
		field string
	}{
		{EndpointInput{Method: "TRACE", Route: "/x"}, "method"},
		{EndpointInput{Method: "", Route: "/x"}, "method"},
		{EndpointInput{Method: "GET", Route: "products"}, "route"},
		{EndpointInput{Method: "GET", Route: "/a b"}, "route"},
		{EndpointInput{Method: "GET", Route: ""}, "route"},
		{EndpointInput{Method: "GET", Route: "/x", AuthRulesJSON: "bukan json"}, "authRulesJson"},
		{EndpointInput{Method: "GET", Route: "/x", AuthRulesJSON: "[1]"}, "authRulesJson"},
		{EndpointInput{Method: "GET", Route: "/x", Status: "archived"}, "status"},
	}
	for _, tc := range cases {
		_, err := env.svc.CreateEndpoint(env.ctx, projectID, tc.input)
		if err == nil {
			t.Errorf("input %+v harus ditolak", tc.input)
			continue
		}
		requireCodeField(t, err, apperr.CodeValInvalid, tc.field)
	}
	if _, err := env.svc.CreateEndpoint(env.ctx, "tidak-ada", EndpointInput{Method: "GET", Route: "/x"}); err == nil {
		t.Fatal("proyek tidak ada harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// List + filter proyek.
	list, err := env.svc.ListEndpoints(env.ctx, projectID)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListEndpoints = %d, %v", len(list), err)
	}
	if list[0].Method != "GET" || list[1].Method != "POST" {
		t.Errorf("urutan endpoint = %+v", list)
	}

	// Update draft → lock lewat update; versi naik.
	locked, err := env.svc.UpdateEndpoint(env.ctx, projectID, ep.ID, EndpointInput{
		Method: "POST", Route: "/api/v2/products", Summary: "Versi 2", Status: "locked",
	})
	if err != nil {
		t.Fatalf("UpdateEndpoint lock: %v", err)
	}
	if locked.Version != 2 || locked.Status != StatusLocked || locked.Route != "/api/v2/products" {
		t.Fatalf("endpoint locked = %+v", locked)
	}
	// Duplikat route saat update ditolak.
	other, _ := env.svc.CreateEndpoint(env.ctx, projectID, EndpointInput{Method: "PUT", Route: "/api/v1/products"})
	if _, err := env.svc.UpdateEndpoint(env.ctx, projectID, other.ID, EndpointInput{
		Method: "PUT", Route: "/api/v1/products",
	}); err == nil {
		// route sendiri boleh
	} else {
		t.Fatalf("update route sendiri harus boleh: %v", err)
	}
	_, err = env.svc.UpdateEndpoint(env.ctx, projectID, other.ID, EndpointInput{Method: "POST", Route: "/api/v2/products"})
	requireCode(t, err, apperr.CodeDBConflict)

	// Endpoint locked: update & delete ditolak.
	_, err = env.svc.UpdateEndpoint(env.ctx, projectID, ep.ID, EndpointInput{Method: "POST", Route: "/api/v3/products"})
	requireCodeField(t, err, apperr.CodeValInvalid, "status")
	if err := env.svc.DeleteEndpoint(env.ctx, projectID, ep.ID); err == nil {
		t.Fatal("delete endpoint locked harus ditolak")
	} else {
		requireCodeField(t, err, apperr.CodeValInvalid, "status")
	}
	// Unlock eksplisit → draft + audit; update & delete kembali boleh.
	unlocked, err := env.svc.UnlockEndpoint(env.ctx, projectID, ep.ID)
	if err != nil || unlocked.Status != StatusDraft {
		t.Fatalf("UnlockEndpoint = %+v, %v", unlocked, err)
	}
	if env.auditCount(t, "backend.endpoint.unlock") != 1 {
		t.Errorf("audit unlock = %d", env.auditCount(t, "backend.endpoint.unlock"))
	}
	_, details := env.lastAuditDetails(t, "backend.endpoint.unlock")
	if details["route"] != "/api/v2/products" || details["method"] != "POST" {
		t.Errorf("audit unlock details = %+v", details)
	}
	// Unlock kedua (sudah draft) tidak menambah audit.
	if _, err := env.svc.UnlockEndpoint(env.ctx, projectID, ep.ID); err != nil {
		t.Fatalf("UnlockEndpoint kedua: %v", err)
	}
	if env.auditCount(t, "backend.endpoint.unlock") != 1 {
		t.Errorf("unlock no-op menambah audit")
	}
	updated, err := env.svc.UpdateEndpoint(env.ctx, projectID, ep.ID, EndpointInput{
		Method: "PATCH", Route: "/api/v3/products", Summary: "Update setelah unlock",
	})
	if err != nil || updated.Version != 3 || updated.Method != "PATCH" {
		t.Fatalf("UpdateEndpoint setelah unlock = %+v, %v", updated, err)
	}
	if err := env.svc.DeleteEndpoint(env.ctx, projectID, ep.ID); err != nil {
		t.Fatalf("DeleteEndpoint draft: %v", err)
	}
	if env.auditCount(t, "backend.endpoint.delete") != 1 {
		t.Errorf("audit delete = %d", env.auditCount(t, "backend.endpoint.delete"))
	}
	// Endpoint lain proyek: update/delete/unlock → 404.
	if _, err := env.svc.UpdateEndpoint(env.ctx, otherProject, other.ID, EndpointInput{Method: "GET", Route: "/x"}); err == nil {
		t.Fatal("update lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.DeleteEndpoint(env.ctx, otherProject, other.ID); err == nil {
		t.Fatal("delete lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.UnlockEndpoint(env.ctx, otherProject, other.ID); err == nil {
		t.Fatal("unlock lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}
