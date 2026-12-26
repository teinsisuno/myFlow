package convert

import (
	"context"
	"strings"

	"myflow/internal/uiux"
)

// applyUIUX membuat halaman untuk route yang belum ada; halaman yang sudah ada
// tidak pernah ditimpa.
func (s *Service) applyUIUX(ctx context.Context, projectID string, out uiuxOutput) (applyResult, error) {
	existing, err := s.uiux.ListPages(ctx, projectID)
	if err != nil {
		return applyResult{}, err
	}
	routes := map[string]bool{}
	routeIDs := map[string]string{}
	for _, p := range existing {
		lroute := strings.ToLower(strings.TrimSpace(p.Route))
		routes[lroute] = true
		routeIDs[lroute] = p.ID
	}
	created, skipped := 0, 0
	warnings := []string{}
	ptrs := make([]pointerRow, 0)

	for _, p := range out.Pages {
		route := strings.TrimSpace(p.Route)
		name := strings.TrimSpace(p.Name)
		if route == "" || name == "" {
			skipped++
			continue
		}
		lroute := strings.ToLower(route)
		if routes[lroute] {
			skipped++
			if id, ok := routeIDs[lroute]; ok {
				ptrs = append(ptrs, pointerRows("ui_page", id, p.Pointers)...)
			}
			continue
		}
		page, err := s.uiux.CreatePage(ctx, projectID, uiux.PageInput{
			Name: name, Route: route, Description: p.Description,
		})
		if err != nil {
			skipped++
			warnings = append(warnings, "halaman "+route+": "+errMessage(err))
			continue
		}
		routes[lroute] = true
		routeIDs[lroute] = page.ID
		created++
		ptrs = append(ptrs, pointerRows("ui_page", page.ID, p.Pointers)...)
	}
	return applyResult{
		Summary: map[string]any{"created": created, "updated": 0, "skipped": skipped, "warnings": warnings},
		Module:  ModuleUIUX, Pointers: ptrs,
	}, nil
}
