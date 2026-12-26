package convert

import (
	"context"
	"encoding/json"

	"myflow/internal/architecture"
)

func (s *Service) applyArchDecisions(ctx context.Context, projectID string, out decisionsOutput) (applyResult, error) {
	raw, err := json.Marshal(toDecisionsDoc(out))
	if err != nil {
		return applyResult{}, err
	}
	doc, updated, err := s.arch.ApplyConvertedDraft(ctx, projectID, architecture.DocTabDecisions, raw)
	if err != nil {
		return applyResult{}, err
	}
	summary := map[string]any{"updated": updated, "items": len(out.Decisions)}
	if !updated {
		summary["skippedFinal"] = true
	}
	return applyResult{
		Summary: summary, Module: ModuleArchitecture,
		EntityType: "architecture_document", EntityID: doc.ID,
		Pointers: pointerRows("architecture_document", doc.ID, out.Pointers),
	}, nil
}

func (s *Service) applyArchStructure(ctx context.Context, projectID string, out structureOutput) (applyResult, error) {
	raw, err := json.Marshal(toStructureDoc(out))
	if err != nil {
		return applyResult{}, err
	}
	doc, updated, err := s.arch.ApplyConvertedDraft(ctx, projectID, architecture.DocTabStructure, raw)
	if err != nil {
		return applyResult{}, err
	}
	summary := map[string]any{"updated": updated, "items": len(out.Modules), "entries": len(out.Entries)}
	if !updated {
		summary["skippedFinal"] = true
	}
	return applyResult{
		Summary: summary, Module: ModuleArchitecture,
		EntityType: "architecture_document", EntityID: doc.ID,
		Pointers: pointerRows("architecture_document", doc.ID, out.Pointers),
	}, nil
}

func (s *Service) applyArchDB(ctx context.Context, projectID string, out dbDiagramOutput) (applyResult, error) {
	raw, err := json.Marshal(toDBDiagramDoc(out))
	if err != nil {
		return applyResult{}, err
	}
	doc, updated, err := s.arch.ApplyConvertedDraft(ctx, projectID, architecture.DocTabDBDiagram, raw)
	if err != nil {
		return applyResult{}, err
	}
	summary := map[string]any{"updated": updated}
	if !updated {
		summary["skippedFinal"] = true
	}
	return applyResult{
		Summary: summary, Module: ModuleArchitecture,
		EntityType: "architecture_document", EntityID: doc.ID,
		Pointers: pointerRows("architecture_document", doc.ID, out.Pointers),
	}, nil
}
