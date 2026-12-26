package convert

import "context"

// runAnalysis adalah stub sementara (Task 7): orkestrasi analisis AI lengkap
// diimplementasikan task berikutnya.
func (s *Service) runAnalysis(_ context.Context, _, conversionID string) {
	_ = s.setConversionStatus(context.Background(), conversionID, StatusReady)
}
