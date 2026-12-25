package backend

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestSchemaSaveLockedColumnsAndDelete(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	otherProject := env.createProject(t, "Lain")

	sc, err := env.svc.SaveSchema(env.ctx, projectID, SchemaInput{
		TableName: "products", Description: "Katalog produk",
		Columns: []ColumnInput{
			{Name: "id", DataType: "INTEGER", Nullable: false, Locked: true, Notes: "PK"},
			{Name: "name", DataType: "TEXT", Nullable: false},
			{Name: "price", DataType: "NUMERIC(12,2)", Nullable: true},
		},
	})
	if err != nil {
		t.Fatalf("SaveSchema create: %v", err)
	}
	if sc.ID == "" || sc.TableName != "products" || len(sc.Columns) != 3 || sc.Columns[0].Position != 0 || sc.Columns[2].Position != 2 {
		t.Fatalf("schema dibuat = %+v", sc)
	}
	if !sc.Columns[0].Locked || sc.Columns[0].Nullable || sc.Columns[0].Notes != "PK" {
		t.Errorf("kolom id = %+v", sc.Columns[0])
	}
	if env.auditCount(t, "backend.schema.create") != 1 {
		t.Errorf("audit create = %d", env.auditCount(t, "backend.schema.create"))
	}
	// Duplikat nama tabel (case-insensitive) di proyek sama & validasi input.
	_, err = env.svc.SaveSchema(env.ctx, projectID, SchemaInput{TableName: "PRODUCTS"})
	requireCodeField(t, err, apperr.CodeDBConflict, "tableName")
	badInputs := []struct {
		in    SchemaInput
		field string
	}{
		{SchemaInput{TableName: "9bad"}, "tableName"},
		{SchemaInput{TableName: "a b"}, "tableName"},
		{SchemaInput{TableName: "ok", Columns: []ColumnInput{{Name: "x y", DataType: "TEXT"}}}, "columns"},
		{SchemaInput{TableName: "ok", Columns: []ColumnInput{{Name: "x", DataType: ""}}}, "columns"},
		{SchemaInput{TableName: "ok", Columns: []ColumnInput{{Name: "x", DataType: "TEXT;DROP"}}}, "columns"},
		{SchemaInput{TableName: "ok", Columns: []ColumnInput{{Name: "x", DataType: "TEXT"}, {Name: "X", DataType: "INTEGER"}}}, "columns"},
	}
	for _, tc := range badInputs {
		_, err := env.svc.SaveSchema(env.ctx, projectID, tc.in)
		if err == nil {
			t.Errorf("input invalid %+v harus ditolak", tc.in)
			continue
		}
		requireCodeField(t, err, apperr.CodeValInvalid, tc.field)
	}

	// Update: ubah kolom tidak terkunci, tambah kolom baru, hapus price; kolom locked tetap.
	updated, err := env.svc.SaveSchema(env.ctx, projectID, SchemaInput{
		ID: sc.ID, TableName: "products", Description: "Katalog v2",
		Columns: []ColumnInput{
			{Name: "id", DataType: "INTEGER", Nullable: false, Locked: true, Notes: "PK"},
			{Name: "name", DataType: "VARCHAR(200)", Nullable: false, Notes: "nama produk"},
			{Name: "sku", DataType: "TEXT", Nullable: false, Locked: true},
		},
	})
	if err != nil {
		t.Fatalf("SaveSchema update: %v", err)
	}
	if updated.Description != "Katalog v2" || len(updated.Columns) != 3 {
		t.Fatalf("schema update = %+v", updated)
	}
	byName := map[string]Column{}
	for _, c := range updated.Columns {
		byName[c.Name] = c
	}
	if byName["name"].DataType != "VARCHAR(200)" || byName["name"].Notes != "nama produk" {
		t.Errorf("kolom name tidak ter-update: %+v", byName["name"])
	}
	if _, ok := byName["price"]; ok {
		t.Errorf("kolom price (tidak terkunci) harus terhapus")
	}
	if !byName["sku"].Locked || byName["sku"].ID == "" {
		t.Errorf("kolom sku baru = %+v", byName["sku"])
	}
	// Kolom locked name? name tidak locked; sku locked sekarang.
	lockCases := []struct {
		name string
		cols []ColumnInput
	}{
		{"ubah tipe kolom terkunci", []ColumnInput{
			{Name: "id", DataType: "TEXT", Nullable: false, Locked: true, Notes: "PK"},
			{Name: "name", DataType: "TEXT", Nullable: false},
			{Name: "sku", DataType: "TEXT", Nullable: false, Locked: true},
		}},
		{"ubah nullable kolom terkunci", []ColumnInput{
			{Name: "id", DataType: "INTEGER", Nullable: true, Locked: true, Notes: "PK"},
			{Name: "name", DataType: "TEXT", Nullable: false},
			{Name: "sku", DataType: "TEXT", Nullable: false, Locked: true},
		}},
		{"ubah notes kolom terkunci", []ColumnInput{
			{Name: "id", DataType: "INTEGER", Nullable: false, Locked: true, Notes: "diubah"},
			{Name: "name", DataType: "TEXT", Nullable: false},
			{Name: "sku", DataType: "TEXT", Nullable: false, Locked: true},
		}},
		{"buka kunci lewat save", []ColumnInput{
			{Name: "id", DataType: "INTEGER", Nullable: false, Locked: false, Notes: "PK"},
			{Name: "name", DataType: "TEXT", Nullable: false},
			{Name: "sku", DataType: "TEXT", Nullable: false, Locked: true},
		}},
		{"hapus kolom terkunci", []ColumnInput{
			{Name: "name", DataType: "TEXT", Nullable: false},
			{Name: "sku", DataType: "TEXT", Nullable: false, Locked: true},
		}},
	}
	for _, tc := range lockCases {
		_, err := env.svc.SaveSchema(env.ctx, projectID, SchemaInput{ID: sc.ID, TableName: "products", Columns: tc.cols})
		if err == nil {
			t.Errorf("%s: harus ditolak", tc.name)
			continue
		}
		ae := requireCodeField(t, err, apperr.CodeValInvalid, "columns")
		if ae.Details["column"] == nil {
			t.Errorf("%s: detail column tidak ada", tc.name)
		}
	}
	// Tidak ada perubahan DB setelah penolakan.
	list, err := env.svc.ListSchemas(env.ctx, projectID)
	if err != nil || len(list) != 1 || len(list[0].Columns) != 3 || list[0].Columns[0].DataType != "INTEGER" {
		t.Fatalf("schema berubah setelah penolakan: %+v, %v", list, err)
	}

	// Delete schema ditolak bila direferensikan binding; boleh setelah tidak.
	nodeID := env.createNode(t, projectID, env.createPage(t, projectID, "P"), "prod-btn-01")
	binding, err := env.svc.CreateBinding(env.ctx, projectID, BindingInput{
		NodeID: nodeID,
		DBMappingJSON: `{"table":"products","columns":[` +
			`{"name":"id","type":"INTEGER","nullable":false,"locked":true},{"name":"sku","type":"TEXT","nullable":false,"locked":true}]}`,
	})
	if err != nil {
		t.Fatalf("CreateBinding mapping: %v", err)
	}
	err = env.svc.DeleteSchema(env.ctx, projectID, sc.ID)
	requireCode(t, err, apperr.CodeDBConflict)
	if err := env.svc.DeleteBinding(env.ctx, projectID, binding.ID); err != nil {
		t.Fatalf("DeleteBinding: %v", err)
	}
	if err := env.svc.DeleteSchema(env.ctx, projectID, sc.ID); err != nil {
		t.Fatalf("DeleteSchema: %v", err)
	}
	if n := env.countRows(t, "database_columns", "schema_id = ?", sc.ID); n != 0 {
		t.Errorf("kolom tidak ter-cascade: %d", n)
	}
	if env.auditCount(t, "backend.schema.delete") != 1 {
		t.Errorf("audit delete = %d", env.auditCount(t, "backend.schema.delete"))
	}

	// Isolasi proyek: SaveSchema dengan ID milik proyek lain → 404; ListSchemas proyek lain kosong.
	otherSchema, err := env.svc.SaveSchema(env.ctx, otherProject, SchemaInput{TableName: "orders"})
	if err != nil {
		t.Fatalf("SaveSchema proyek lain: %v", err)
	}
	if _, err := env.svc.SaveSchema(env.ctx, otherProject, SchemaInput{ID: sc.ID, TableName: "x"}); err == nil {
		t.Fatal("update lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	otherList, err := env.svc.ListSchemas(env.ctx, otherProject)
	if err != nil || len(otherList) != 1 || otherList[0].ID != otherSchema.ID {
		t.Fatalf("ListSchemas proyek lain = %+v, %v", otherList, err)
	}
	if _, err := env.svc.SaveSchema(env.ctx, projectID, SchemaInput{TableName: strings.Repeat("a", maxTableNameLen+1)}); err == nil {
		t.Fatal("nama tabel terlalu panjang harus ditolak")
	}
}
