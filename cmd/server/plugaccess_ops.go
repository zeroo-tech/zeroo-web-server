//go:build plugaccess

package main

import (
	"context"
	"errors"
	"strconv"
	"strings"

	controlapp "zweb-server/internal/application/control"
	playbackapp "zweb-server/internal/application/playback"
	pluginaccessapp "zweb-server/internal/application/pluginaccess"
	"zweb-server/internal/domain/device"
	"zweb-server/internal/domain/plugin"
	"zweb-server/internal/domain/port"
)

// pluginOpsAdapter 把插件 IPC 适配为回放（playback.PluginPlaybacker）与控制
// （control.PluginOps）能力；两者共用同一套「解析在线插件 → 出站调用 → 会话丢失补登录重试」。
type pluginOpsAdapter struct {
	repo    plugin.Repository
	devices device.Repository
	factory port.IPCClientFactory
}

func (a *pluginOpsAdapter) client(deviceID int64, instanceID string) (port.IPCClient, error) {
	var (
		pl  *plugin.Plugin
		err error
	)
	if instanceID != "" {
		pl, err = a.repo.GetPluginByInstance(instanceID)
	} else if deviceID > 0 {
		var b *device.Binding
		if b, err = a.devices.GetBindingByDevice(deviceID); err == nil {
			pl, err = pluginaccessapp.ResolveBindingPlugin(a.devices, a.repo, b)
		}
	}
	if err != nil {
		return nil, err
	}
	if pl == nil || !pl.Online || pl.Endpoint == "" {
		return nil, errors.New("插件未在线或不可用")
	}
	return a.factory.For(pl.Endpoint, plugin.AgentAccessToken(a.repo, pl.AgentID)), nil
}

// call 执行一次插件调用；若失败原因是「设备未登录」（插件进程重启丢会话），
// 用绑定参数补登录后重试一次，其余错误原样返回。
func (a *pluginOpsAdapter) call(ctx context.Context, deviceID int64, instanceID string, fn func(c port.IPCClient) error) error {
	c, err := a.client(deviceID, instanceID)
	if err != nil {
		return err
	}
	err = fn(c)
	if err != nil && port.IsNotLoggedIn(err) {
		if b, berr := a.devices.GetBindingByDevice(deviceID); berr == nil && b != nil {
			if _, lerr := c.Login(ctx, b.ExternalID, port.DriverParams(b.ConfigJSON)); lerr == nil {
				err = fn(c)
			}
		}
	}
	return err
}

// ===== playback.PluginPlaybacker =====

func (a *pluginOpsAdapter) QueryRecords(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, stream string, fromMs, toMs int64) ([]port.RecordedSegment, error) {
	var recs []port.IPCRecord
	err := a.call(ctx, deviceID, instanceID, func(c port.IPCClient) error {
		var e error
		recs, e = c.RecordQuery(ctx, deviceUID, channelKey, stream, fromMs, toMs)
		return e
	})
	if err != nil {
		return nil, err
	}
	out := make([]port.RecordedSegment, 0, len(recs))
	for _, r := range recs {
		if r.EndMs <= r.StartMs {
			continue
		}
		out = append(out, port.RecordedSegment{
			StartMs: r.StartMs, EndMs: r.EndMs,
			DurationMs: r.EndMs - r.StartMs, SizeBytes: r.SizeBytes,
		})
	}
	return out, nil
}

func (a *pluginOpsAdapter) Start(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, stream string, startMs, endMs int64, push *playbackapp.PluginPush) (*playbackapp.PluginPlaybackSource, error) {
	var p *port.IPCPushParams
	if push != nil {
		p = &port.IPCPushParams{SDPIP: push.SDPIP, RTPPort: push.RTPPort, Mode: push.Mode}
	}
	var src *port.IPCStreamSource
	err := a.call(ctx, deviceID, instanceID, func(c port.IPCClient) error {
		var e error
		src, e = c.StartPlayback(ctx, deviceUID, channelKey, stream, startMs, endMs, p)
		return e
	})
	if err != nil {
		return nil, err
	}
	out := &playbackapp.PluginPlaybackSource{}
	if src != nil {
		out.Transport = src.Transport
		out.RTSPURL = src.RTSPURL
	}
	if out.Transport == "" && strings.TrimSpace(out.RTSPURL) != "" {
		out.Transport = "rtsp_url"
	}
	if out.Transport == "" {
		out.Transport = "rtp_push"
	}
	return out, nil
}

func (a *pluginOpsAdapter) Stop(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, stream string) error {
	return a.call(ctx, deviceID, instanceID, func(c port.IPCClient) error {
		return c.StopPlayback(ctx, deviceUID, channelKey, stream)
	})
}

// ===== control.PluginOps =====

func (a *pluginOpsAdapter) PTZ(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, direction string, speed int) error {
	return a.call(ctx, deviceID, instanceID, func(c port.IPCClient) error {
		return c.PTZ(ctx, deviceUID, channelKey, direction, speed)
	})
}

func (a *pluginOpsAdapter) ListPresets(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey string) ([]controlapp.Preset, error) {
	var list []port.IPCPreset
	err := a.call(ctx, deviceID, instanceID, func(c port.IPCClient) error {
		var e error
		list, e = c.ListPresets(ctx, deviceUID, channelKey)
		return e
	})
	if err != nil {
		return nil, err
	}
	out := make([]controlapp.Preset, 0, len(list))
	for _, p := range list {
		id := strings.TrimSpace(p.ID)
		if id == "" && p.Index > 0 {
			id = strconv.Itoa(p.Index)
		}
		if id == "" {
			continue
		}
		out = append(out, controlapp.Preset{ID: id, Name: p.Name})
	}
	return out, nil
}

func (a *pluginOpsAdapter) SetPreset(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey string, presetNo int, name string) (*controlapp.Preset, error) {
	if presetNo <= 0 {
		return nil, errors.New("预置位编号非法")
	}
	if err := a.call(ctx, deviceID, instanceID, func(c port.IPCClient) error {
		return c.SavePreset(ctx, deviceUID, channelKey, presetNo, name)
	}); err != nil {
		return nil, err
	}
	return &controlapp.Preset{ID: strconv.Itoa(presetNo), Name: name}, nil
}

func (a *pluginOpsAdapter) GotoPreset(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, presetID string) error {
	no, err := strconv.Atoi(strings.TrimSpace(presetID))
	if err != nil || no <= 0 {
		return errors.New("预置位编号非法")
	}
	return a.call(ctx, deviceID, instanceID, func(c port.IPCClient) error {
		return c.GotoPreset(ctx, deviceUID, channelKey, no)
	})
}

func (a *pluginOpsAdapter) RemovePreset(ctx context.Context, instanceID string, deviceID int64, deviceUID, channelKey, presetID string) error {
	no, err := strconv.Atoi(strings.TrimSpace(presetID))
	if err != nil || no <= 0 {
		return errors.New("预置位编号非法")
	}
	return a.call(ctx, deviceID, instanceID, func(c port.IPCClient) error {
		return c.DeletePreset(ctx, deviceUID, channelKey, no)
	})
}

// wirePluginOps 注入插件协议回放与控制适配（plugaccess 编译时由 registerPluginAccess 调用）。
func wirePluginOps(playbackSvc *playbackapp.Service, controlSvc *controlapp.Service, repo plugin.Repository, devices device.Repository, factory port.IPCClientFactory) {
	ops := &pluginOpsAdapter{repo: repo, devices: devices, factory: factory}
	if playbackSvc != nil {
		playbackSvc.SetPluginPlaybacker(ops)
	}
	if controlSvc != nil {
		controlSvc.SetPluginOps(ops)
	}
}
