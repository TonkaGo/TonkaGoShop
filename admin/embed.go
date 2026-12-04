package admin

import "embed"

//go:embed templates/*.html static/*
var Files embed.FS
