//go:build plugaccess

package main

import (
	"log"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"zweb-server/internal/config"
	"zweb-server/internal/procjob"
)

// maybeSpawnLocalAgent 在 agent.mode=local（缺省）时拉起并守护 zws-agent。
// agent 作为 server 子进程运行，配合 procjob（Windows Job / Linux Pdeathsig）
// 保证 server 退出或崩溃时 agent 一并被回收，不留孤儿。
func maybeSpawnLocalAgent(cfg *config.Config, agentToken string) {
	mode := strings.ToLower(strings.TrimSpace(cfg.Agent.Mode))
	if mode == "" {
		mode = "local"
	}
	// 环境变量可临时覆盖配置（如调试时设 ZWS_AGENT_MODE=off 只起平台）。
	if envMode := strings.ToLower(strings.TrimSpace(os.Getenv("ZWS_AGENT_MODE"))); envMode != "" {
		mode = envMode
	}
	if mode != "local" {
		log.Printf("[agent] 托管模式=%s，不派生 zws-agent", mode)
		return
	}
	exe := strings.TrimSpace(cfg.Agent.Exe)
	if exe == "" {
		exe = "bin/zws-agent"
	}
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(exe), ".exe") {
		// 配置里写不带后缀的路径（bin/agent/zws-agent），Windows 自动补 .exe。
		if _, err := os.Stat(exe); err != nil {
			exe += ".exe"
		}
	}
	if _, err := os.Stat(exe); err != nil {
		log.Printf("[agent] 未找到 %s，跳过本地托管（可先构建 cmd/zws-agent，或设 agent.mode=remote）", exe)
		return
	}

	args := make([]string, 0, 8)
	if c := strings.TrimSpace(cfg.Agent.Config); c != "" {
		args = append(args, "-config", c)
	}
	args = append(args, "-platform-url", "http://127.0.0.1:"+strconv.Itoa(cfg.Server.Port))
	token := strings.TrimSpace(cfg.Agent.Token)
	if token == "" {
		token = agentToken
	}
	if token != "" {
		// 以「接入口令」注入：agent 首连时用它在平台换取各自的独占口令并持久化。
		args = append(args, "-enroll-token", token)
	}
	args = append(args, cfg.Agent.Args...)

	job, err := procjob.New()
	if err != nil {
		log.Printf("[agent] Job 对象创建失败（%v），孤儿保护降级", err)
	}

	go func() {
		backoff := time.Second
		for {
			cmd := exec.Command(exe, args...)
			cmd.Env = os.Environ()
			if job != nil {
				job.Attach(cmd)
			}
			if err := cmd.Start(); err != nil {
				log.Printf("[agent] 启动 zws-agent 失败: %v；%s 后重试", err, backoff)
				time.Sleep(backoff)
				backoff = nextBackoff(backoff)
				continue
			}
			if job != nil {
				if err := job.Assign(cmd.Process); err != nil {
					log.Printf("[agent] 加入 Job 失败（pid=%d，孤儿保护失效）: %v", cmd.Process.Pid, err)
				}
			}
			log.Printf("[agent] zws-agent 已启动 pid=%d", cmd.Process.Pid)
			started := time.Now()
			err := cmd.Wait()
			if time.Since(started) > time.Minute {
				backoff = time.Second // 稳定运行过，重置退避
			}
			log.Printf("[agent] zws-agent 退出（%v）；%s 后重启", err, backoff)
			time.Sleep(backoff)
			backoff = nextBackoff(backoff)
		}
	}()
}

func nextBackoff(d time.Duration) time.Duration {
	d *= 2
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d
}
