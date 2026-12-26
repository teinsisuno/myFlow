package main

import (
	"context"

	"myflow/internal/convert"
)

// convertBinding menjalankan binding fitur Convert dengan auth guard.
func (a *App) convertBinding(op string, fn func(ctx context.Context, svc *convert.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.convert)
	})
}

// ConvertStart memvalidasi input, membuat proyek + konversi, lalu menjalankan
// penyiapan workspace di latar belakang.
func (a *App) ConvertStart(input convert.StartInput) (res convert.StartResult, err error) {
	err = a.convertBinding("ConvertStart", func(ctx context.Context, svc *convert.Service) error {
		var e error
		res, e = svc.Start(ctx, input)
		return e
	})
	return res, err
}

// ConvertGet mengembalikan konversi terbaru proyek beserta langkah & jumlah pointer.
func (a *App) ConvertGet(projectID string) (res convert.Conversion, err error) {
	err = a.convertBinding("ConvertGet", func(ctx context.Context, svc *convert.Service) error {
		var e error
		res, e = svc.Get(ctx, projectID)
		return e
	})
	return res, err
}

// ConvertStartAnalysis memulai atau mengulang analisis AI seluruh langkah.
func (a *App) ConvertStartAnalysis(projectID string) (res convert.Conversion, err error) {
	err = a.convertBinding("ConvertStartAnalysis", func(ctx context.Context, svc *convert.Service) error {
		var e error
		res, e = svc.StartAnalysis(ctx, projectID)
		return e
	})
	return res, err
}

// ConvertRetryStep mengulang satu langkah konversi.
func (a *App) ConvertRetryStep(projectID, step string) (res convert.Conversion, err error) {
	err = a.convertBinding("ConvertRetryStep", func(ctx context.Context, svc *convert.Service) error {
		var e error
		res, e = svc.RetryStep(ctx, projectID, step)
		return e
	})
	return res, err
}

// ConvertCancel membatalkan run konversi aktif proyek.
func (a *App) ConvertCancel(projectID string) (res convert.Conversion, err error) {
	err = a.convertBinding("ConvertCancel", func(ctx context.Context, svc *convert.Service) error {
		var e error
		res, e = svc.Cancel(ctx, projectID)
		return e
	})
	return res, err
}

// ConvertPointersList mengembalikan pointer hasil analisis proyek (module kosong = semua).
func (a *App) ConvertPointersList(projectID, module string) (res []convert.Pointer, err error) {
	err = a.convertBinding("ConvertPointersList", func(ctx context.Context, svc *convert.Service) error {
		var e error
		res, e = svc.PointersList(ctx, projectID, module)
		return e
	})
	return res, err
}
