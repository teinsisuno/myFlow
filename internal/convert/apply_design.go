package convert

import (
	"context"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/design"
)

const convertNotesPrefix = "Convert:"

// applyDesign meng-upsert token (hanya yang kosong/berprefix Convert: yang
// ditimpa; token yang disunting manual dipertahankan) dan membuat komponen
// yang belum ada.
func (s *Service) applyDesign(ctx context.Context, projectID string, out designOutput) (applyResult, error) {
	existingTokens, err := s.design.ListTokens(ctx, projectID)
	if err != nil {
		return applyResult{}, err
	}
	byKey := map[string]design.Token{}
	for _, tok := range existingTokens {
		byKey[strings.ToLower(tok.TokenKey)] = tok
	}
	tokenIDs := map[string]string{}
	created, updated, skipped := 0, 0, 0
	warnings := []string{}

	for _, t := range out.Tokens {
		key := strings.ToLower(strings.TrimSpace(t.TokenKey))
		if key == "" {
			skipped++
			continue
		}
		notes := strings.TrimSpace(t.Notes)
		convNotes := convertNotesPrefix
		if notes != "" {
			convNotes = convertNotesPrefix + " " + notes
		}
		input := design.TokenInput{Category: t.Category, TokenKey: key, Value: t.Value, Notes: convNotes}
		if ex, ok := byKey[key]; ok {
			tokenIDs[key] = ex.ID
			if strings.TrimSpace(ex.Notes) != "" && !strings.HasPrefix(ex.Notes, convertNotesPrefix) {
				skipped++
				continue
			}
			if _, err := s.design.UpdateToken(ctx, projectID, ex.ID, input); err != nil {
				skipped++
				warnings = append(warnings, "token "+key+": "+errMessage(err))
				continue
			}
			updated++
			continue
		}
		createdTok, err := s.design.CreateToken(ctx, projectID, input)
		if err != nil {
			skipped++
			warnings = append(warnings, "token "+key+": "+errMessage(err))
			continue
		}
		byKey[key] = createdTok
		tokenIDs[key] = createdTok.ID
		created++
	}

	existingComps, err := s.design.ListComponents(ctx, projectID)
	if err != nil {
		return applyResult{}, err
	}
	compIDs := map[string]string{}
	for _, c := range existingComps {
		compIDs[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
	}
	for _, c := range out.Components {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			skipped++
			continue
		}
		lname := strings.ToLower(name)
		if _, ok := compIDs[lname]; ok {
			skipped++
			continue
		}
		createdComp, err := s.design.CreateComponent(ctx, projectID, design.ComponentInput{
			Name: name, Category: c.Category, Variant: c.Variant, Description: c.Description,
			HTMLTemplate: c.HTMLTemplate, CSS: c.CSS, Note: "Convert: analisis kode",
		})
		if err != nil {
			skipped++
			warnings = append(warnings, "komponen "+name+": "+errMessage(err))
			continue
		}
		compIDs[lname] = createdComp.ID
		created++
	}

	ptrs := make([]pointerRow, 0, len(out.Pointers))
	for _, p := range out.Pointers {
		key := strings.ToLower(strings.TrimSpace(p.EntityKey))
		if key == "" || strings.TrimSpace(p.Path) == "" {
			continue
		}
		if id, ok := tokenIDs[key]; ok {
			ptrs = append(ptrs, pointerRow{
				EntityType: "design_token", EntityID: id, RelPath: p.Path,
				LineStart: p.LineStart, LineEnd: p.LineEnd, Symbol: p.Symbol, Note: p.Note,
			})
			continue
		}
		if id, ok := compIDs[key]; ok {
			ptrs = append(ptrs, pointerRow{
				EntityType: "design_component", EntityID: id, RelPath: p.Path,
				LineStart: p.LineStart, LineEnd: p.LineEnd, Symbol: p.Symbol, Note: p.Note,
			})
		}
	}
	return applyResult{
		Summary: map[string]any{"created": created, "updated": updated, "skipped": skipped, "warnings": warnings},
		Module:  ModuleDesign, Pointers: ptrs,
	}, nil
}

func errMessage(err error) string {
	if ae := apperr.From(err); ae != nil && strings.TrimSpace(ae.Message) != "" {
		return ae.Message
	}
	if err == nil {
		return ""
	}
	return err.Error()
}
