// Package redisprobe 极简 Redis 状态探测：按已保存配置建连，必要时 AUTH，然后 PING。
// 只用于基础设施页的连接状态展示，不承担业务读写（无第三方客户端依赖）。
package redisprobe

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"zweb-server/internal/config"
)

// Client 以构造时的配置快照做探测（保存新配置后需重启才反映到状态上）。
type Client struct {
	addr     string
	password string
	timeout  time.Duration
}

func New(cfg config.RedisConfig) *Client {
	return &Client{addr: cfg.Addr(), password: cfg.Password, timeout: 2 * time.Second}
}

// Ping 建连并执行 AUTH/PING；地址为空返回「未配置」。
func (c *Client) Ping() error {
	if c.addr == "" {
		return errors.New("未配置 Redis 地址")
	}
	timeout := c.timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	conn, err := net.DialTimeout("tcp", c.addr, timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	if c.password != "" {
		if err := command(conn, "AUTH", c.password); err != nil {
			return fmt.Errorf("AUTH 失败: %w", err)
		}
	}
	return command(conn, "PING")
}

// command 发送一条 RESP 命令并读取回复；错误回复（-ERR）转 error。
func command(conn net.Conn, args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return err
	}
	r := bufio.NewReader(conn)
	line, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return errors.New("空回复")
	}
	switch line[0] {
	case '+', ':':
		return nil
	case '-':
		return errors.New(line[1:])
	case '$':
		if line == "$-1" {
			return nil
		}
		_, err := r.ReadString('\n')
		return err
	case '*':
		// 数组回复：逐元素读取（内容不解析，命令是否成功看首行/元素错误）。
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return fmt.Errorf("非法数组回复: %s", line)
		}
		for i := 0; i < n; i++ {
			h, err := r.ReadString('\n')
			if err != nil {
				return err
			}
			h = strings.TrimRight(h, "\r\n")
			if strings.HasPrefix(h, "-") {
				return errors.New(h[1:])
			}
			if strings.HasPrefix(h, "$") && h != "$-1" {
				if _, err := r.ReadString('\n'); err != nil {
					return err
				}
			}
		}
		return nil
	default:
		return fmt.Errorf("未知回复: %s", line)
	}
}
