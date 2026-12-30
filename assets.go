package promoradar

import "embed"

// StaticFS embeds the static web UI assets into the binary.
//
//go:embed static/*
var StaticFS embed.FS
