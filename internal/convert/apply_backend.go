package convert

import (
	"context"
	"strings"

	"myflow/internal/backend"
)

// applyBackend membuat endpoint/skema yang belum ada dan hanya memperbarui
// endpoint draft kosong / skema tanpa kolom terkunci. Item yang terkunci atau
// sudah berisi dilewati dengan peringatan.
func (s *Service) applyBackend(ctx context.Context, projectID string, out backendOutput) (applyResult, error) {
	endpoints, err := s.backend.ListEndpoints(ctx, projectID)
	if err != nil {
		return applyResult{}, err
	}
	epKey := func(method, route string) string {
		return strings.ToUpper(strings.TrimSpace(method)) + " " + strings.TrimSpace(route)
	}
	epByKey := map[string]backend.Endpoint{}
	for _, ep := range endpoints {
		epByKey[epKey(ep.Method, ep.Route)] = ep
	}
	epIDs := map[string]string{}
	created, updated, skipped := 0, 0, 0
	warnings := []string{}
	ptrs := make([]pointerRow, 0)

	for _, e := range out.Endpoints {
		key := epKey(e.Method, e.Route)
		if strings.TrimSpace(e.Method) == "" || strings.TrimSpace(e.Route) == "" {
			skipped++
			continue
		}
		if ex, ok := epByKey[key]; ok {
			epIDs[key] = ex.ID
			if ex.Status == backend.StatusDraft && strings.TrimSpace(ex.Summary) == "" &&
				strings.TrimSpace(ex.Description) == "" && (strings.TrimSpace(e.Summary) != "" || strings.TrimSpace(e.Description) != "") {
				_, uerr := s.backend.UpdateEndpoint(ctx, projectID, ex.ID, backend.EndpointInput{
					Method: ex.Method, Route: ex.Route, Summary: e.Summary, Description: e.Description,
					AuthRulesJSON: ex.AuthRulesJSON, Status: ex.Status,
				})
				if uerr != nil {
					skipped++
					warnings = append(warnings, "endpoint "+key+": "+errMessage(uerr))
					continue
				}
				updated++
			} else {
				skipped++
			}
			continue
		}
		ep, cerr := s.backend.CreateEndpoint(ctx, projectID, backend.EndpointInput{
			Method: e.Method, Route: e.Route, Summary: e.Summary, Description: e.Description,
		})
		if cerr != nil {
			skipped++
			warnings = append(warnings, "endpoint "+key+": "+errMessage(cerr))
			continue
		}
		epByKey[key] = ep
		epIDs[key] = ep.ID
		created++
	}
	for _, e := range out.Endpoints {
		key := epKey(e.Method, e.Route)
		if id, ok := epIDs[key]; ok {
			ptrs = append(ptrs, pointerRows("api_endpoint", id, e.Pointers)...)
		}
	}

	schemas, err := s.backend.ListSchemas(ctx, projectID)
	if err != nil {
		return applyResult{}, err
	}
	schByTable := map[string]backend.Schema{}
	for _, sc := range schemas {
		schByTable[strings.ToLower(strings.TrimSpace(sc.TableName))] = sc
	}
	schIDs := map[string]string{}
	toColumns := func(cols []backendColumnItem) []backend.ColumnInput {
		out := make([]backend.ColumnInput, 0, len(cols))
		for _, c := range cols {
			out = append(out, backend.ColumnInput{
				Name: c.Name, DataType: c.DataType, Nullable: c.Nullable, Notes: c.Notes,
			})
		}
		return out
	}
	for _, sc := range out.Schemas {
		table := strings.TrimSpace(sc.TableName)
		if table == "" {
			skipped++
			continue
		}
		ltable := strings.ToLower(table)
		if ex, ok := schByTable[ltable]; ok {
			schIDs[ltable] = ex.ID
			hasLocked := false
			for _, c := range ex.Columns {
				if c.Locked {
					hasLocked = true
					break
				}
			}
			if hasLocked {
				skipped++
				warnings = append(warnings, "skema "+table+": memiliki kolom terkunci, dilewati")
				continue
			}
			desc := ex.Description
			if strings.TrimSpace(desc) == "" {
				desc = sc.Description
			}
			if _, serr := s.backend.SaveSchema(ctx, projectID, backend.SchemaInput{
				ID: ex.ID, TableName: ex.TableName, Description: desc, Columns: toColumns(sc.Columns),
			}); serr != nil {
				skipped++
				warnings = append(warnings, "skema "+table+": "+errMessage(serr))
				continue
			}
			updated++
			continue
		}
		saved, serr := s.backend.SaveSchema(ctx, projectID, backend.SchemaInput{
			TableName: table, Description: sc.Description, Columns: toColumns(sc.Columns),
		})
		if serr != nil {
			skipped++
			warnings = append(warnings, "skema "+table+": "+errMessage(serr))
			continue
		}
		schByTable[ltable] = saved
		schIDs[ltable] = saved.ID
		created++
	}
	for _, sc := range out.Schemas {
		ltable := strings.ToLower(strings.TrimSpace(sc.TableName))
		if id, ok := schIDs[ltable]; ok {
			ptrs = append(ptrs, pointerRows("database_schema", id, sc.Pointers)...)
		}
	}

	return applyResult{
		Summary: map[string]any{"created": created, "updated": updated, "skipped": skipped, "warnings": warnings},
		Module:  ModuleBackend, Pointers: ptrs,
	}, nil
}
