// Package netprobe TCP 端口探测（连通性检查用，不做协议握手/凭据校验）。
package netprobe

import (
	"net"
	"time"
)

// TCPProber 对 host:port 做带超时的 TCP 连接探测。
type TCPProber struct {
	Timeout time.Duration
}

// New 默认 3 秒超时。
func New() *TCPProber { return &TCPProber{Timeout: 3 * time.Second} }

// Probe 建立一次 TCP 连接后立即关闭，返回连接错误。
func (p *TCPProber) Probe(addr string) error {
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return err
	}
	return conn.Close()
}
