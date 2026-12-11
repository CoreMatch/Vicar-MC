package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/CoreMatch/Vicar/monitor"
)

type target struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: vicar-mc <config.json>")
	}
	var config monitor.Config
	var file struct {
		Target target `json:"target"`
	}
	if err := monitor.LoadConfig(args[0], &config, &file); err != nil {
		return err
	}
	t := file.Target
	if t.Host == "" || strings.TrimSpace(t.Host) != t.Host || len(t.Host) > 255 || t.Port < 1 || t.Port > 65535 {
		return errors.New("invalid Minecraft target")
	}
	return monitor.Serve(ctx, config, monitor.Profile{
		Command: "mc.status", Capabilities: []string{"mc"},
		Checks: []monitor.Check{{ID: "mc.health", Interval: 30 * time.Second, Probe: func(ctx context.Context) monitor.Result {
			result, _ := ping(ctx, t)
			return result
		}}},
		OnDemandCheck: "mc.health", OnDemandAfter: 45 * time.Second,
		Reply: reply, Notice: notice,
	})
}

func reply(locale string, snapshot monitor.Snapshot) string {
	status := snapshot.Statuses[0]
	observed := status.Observed
	if observed.IsZero() {
		observed = snapshot.Now
	}
	var zh, en string
	switch {
	case status.State == "unavailable":
		zh, en = "Minecraft 入口暂不可连接，连续探测失败", "Minecraft server entry point is unreachable after repeated checks"
	case status.State == "unknown" || !status.Result.OK:
		zh, en = "Minecraft 入口状态未确认", "Minecraft server entry point status is unconfirmed"
	default:
		zh, en = "Minecraft 入口可连接", "Minecraft server entry point is reachable"
		if online := status.Result.Online; online != nil {
			zh += fmt.Sprintf(" · 当前在线 %d 人", *online)
			en += fmt.Sprintf(" · Online: %d", *online)
		}
	}
	if locale == "en" {
		return en + " · " + monitor.Clock(observed)
	}
	return zh + " · " + monitor.Clock(observed)
}

func notice(locale string, changes []monitor.Change, now time.Time) string {
	zh, en := "Minecraft 入口不可用", "Minecraft server entry point is unavailable"
	if changes[0].State == "available" {
		zh, en = "Minecraft 入口已恢复", "Minecraft server entry point has recovered"
	}
	if locale == "en" {
		return en + " · " + monitor.Clock(now)
	}
	return zh + " · " + monitor.Clock(now)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		slog.Error("Minecraft integration stopped", "error", err)
		os.Exit(1)
	}
}
