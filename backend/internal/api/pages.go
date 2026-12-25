package api

import (
	"context"

	"goboard/internal/api/user"
	"goboard/internal/web"
)

// ServePages 由本程序同时提供两端页面，dir 下的 user 与 admin 目录是两端的构建产物。
func (a *App) ServePages(ctx context.Context, dir string) error {
	if err := a.Settings.HostPages(ctx); err != nil {
		return err
	}
	pages, err := web.New(dir, a.Settings, user.PublicConfig, a.Handler)
	if err != nil {
		return err
	}
	a.Handler = pages
	return nil
}
