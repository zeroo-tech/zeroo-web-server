// Command zero-agent is the host-side service that discovers and supervises
// protocol plugins from a local directory, reports them to zweb-server, and
// proxies plugin RPC. 不再支持网页上传安装包：插件随本地目录提供。
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"gopkg.in/yaml.v3"

	"zweb-server/internal/agent"
)

func main() {
	configPath := flag.String("config", "configs/agent.yaml", "agent config file")
	platformURL := flag.String("platform-url", "", "覆盖 yaml 的 platform_url")
	token := flag.String("token", "", "覆盖 yaml 的 token（通常由 server 以 ZWS_AGENT_TOKEN 注入）")
	listen := flag.String("listen", "", "覆盖 yaml 的 listen")
	pluginDir := flag.String("plugin-dir", "", "覆盖 yaml 的 plugin_dir")
	stateFile := flag.String("state-file", "", "覆盖 yaml 的 state_file")
	agentID := flag.String("agent-id", "", "覆盖 yaml 的 agent_id")
	flag.Parse()

	cfg := agent.Config{
		Listen:       "0.0.0.0:19000",
		PluginDir:    "plugins",
		StateFile:    "data/state.json",
		Heartbeat:    "10s",
		StartTimeout: "15s",
	}
	raw, err := os.ReadFile(*configPath)
	if err != nil {
		log.Fatalf("read config %s: %v", *configPath, err)
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		log.Fatalf("parse config %s: %v", *configPath, err)
	}
	// 命令行覆盖优先于 yaml（本地托管模式下由 server 注入）。
	if *platformURL != "" {
		cfg.PlatformURL = *platformURL
	}
	if *token != "" {
		cfg.Token = *token
	}
	if *listen != "" {
		cfg.Listen = *listen
	}
	if *pluginDir != "" {
		cfg.PluginDir = *pluginDir
	}
	if *stateFile != "" {
		cfg.StateFile = *stateFile
	}
	if *agentID != "" {
		cfg.AgentID = *agentID
	}

	a, err := agent.New(cfg)
	if err != nil {
		log.Fatalf("init agent: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
		<-ch
		cancel()
	}()
	if err := a.Run(ctx); err != nil {
		log.Fatalf("agent exit: %v", err)
	}
}
