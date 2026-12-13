package dbus

import (
	"bufio"
	"os/exec"
	"testing"
	"time"

	"github.com/nyakooo/ai-quota/internal/core"
	"github.com/nyakooo/ai-quota/internal/provider"
	"github.com/nyakooo/ai-quota/internal/provider/mock"
)

func TestRefresh(t *testing.T) {
	p := mock.NewCodex()
	s := core.New([]provider.Provider{p}, time.Minute)
	b := Bus{service: s}
	if ok, _ := b.Refresh("missing"); ok {
		t.Error("accepted unknown provider")
	}
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	defer close(release)
	s.SetOnChange(func() { started <- struct{}{}; <-release })
	if ok, _ := b.Refresh(p.ID()); !ok {
		t.Fatal("refresh rejected")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("refresh did not start")
	}
	if ok, _ := b.Refresh(p.ID()); ok {
		t.Error("queued duplicate refresh")
	}
	if ok, _ := b.Refresh(""); !ok {
		t.Error("dropped distinct refresh")
	}
}

func TestExclusiveBusName(t *testing.T) {
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon unavailable")
	}
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr[:len(addr)-1])
	service := core.New(nil, time.Minute)
	first, err := Start(service)
	if err != nil {
		t.Fatal(err)
	}
	defer first.conn.Close()
	if second, err := Start(service); err == nil {
		second.conn.Close()
		t.Fatal("second instance started without owning bus name")
	}
}
