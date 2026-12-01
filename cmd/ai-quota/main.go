package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/nyakooo/ai-quota/internal/core"
	"github.com/nyakooo/ai-quota/internal/dbus"
	"github.com/nyakooo/ai-quota/internal/provider"
	"github.com/nyakooo/ai-quota/internal/provider/antigravity"
	"github.com/nyakooo/ai-quota/internal/provider/codex"
)

func main() {
	codexBinary := os.Getenv("AIQUOTA_CODEX_BIN")
	if codexBinary == "" {
		codexBinary = codex.FindBinary()
	}

	providers := []provider.Provider{
		codex.New(codexBinary),
		antigravity.New(),
	}

	service := core.New(providers, 60*time.Second)
	if err := service.Refresh(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	bus, err := dbus.Start(service)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	service.SetOnChange(bus.EmitSnapshotChanged)
	service.Run(context.Background())
}
