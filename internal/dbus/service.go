package dbus

import (
	"context"

	"github.com/godbus/dbus/v5"
	"github.com/nyakooo/ai-quota/internal/core"
)

const (
	BusName    = "io.github.nyakooo.AIQuota"
	ObjectPath = dbus.ObjectPath("/io/github/nyakooo/AIQuota")
	Interface  = "io.github.nyakooo.AIQuota1"
)

type Bus struct {
	conn    *dbus.Conn
	service *core.Service
}

type exportedAPI struct {
	bus *Bus
}

func Start(service *core.Service) (*Bus, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil, err
	}
	if _, err := conn.RequestName(BusName, dbus.NameFlagDoNotQueue); err != nil {
		_ = conn.Close()
		return nil, err
	}
	bus := &Bus{conn: conn, service: service}
	if err := conn.Export(exportedAPI{bus: bus}, ObjectPath, Interface); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return bus, nil
}

func (b *Bus) GetSnapshot() (string, *dbus.Error) {
	jsonSnapshot, err := b.service.SnapshotJSON()
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return jsonSnapshot, nil
}

func (api exportedAPI) GetSnapshot() (string, *dbus.Error) {
	return api.bus.GetSnapshot()
}

func (api exportedAPI) Refresh(providerID string) (bool, *dbus.Error) {
	return api.bus.Refresh(providerID)
}

func (b *Bus) Refresh(providerID string) (bool, *dbus.Error) {
	go func() {
		if providerID == "" {
			_ = b.service.Refresh(context.Background())
			return
		}
		_, _ = b.service.RefreshProvider(context.Background(), providerID)
	}()
	return true, nil
}

func (b *Bus) EmitSnapshotChanged() {
	jsonSnapshot, err := b.service.SnapshotJSON()
	if err == nil {
		_ = b.conn.Emit(ObjectPath, Interface+".SnapshotChanged", jsonSnapshot)
	}
}
