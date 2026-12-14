// Package redisstore 提供极简 Redis 读写（RESP 协议，仅标准库）。
//
// 只覆盖播放验签密钥所需的子集：GET / SET / SET NX EX。
// 不引入第三方客户端依赖，离线可编译。
package redisstore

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

// Client 单连接短连接的 Redis 客户端（每次操作新建连接，够用且简单）。
type Client struct {
	addr     string
	password string
	timeout  time.Duration
}

// New 由 Redis 配置构造。addr 为空时后续操作返回「未配置」错误。
func New(cfg config.RedisConfig) *Client {
	return &Client{addr: cfg.Addr(), password: cfg.Password, timeout: 3 * time.Second}
}

func (c *Client) dial() (net.Conn, error) {
	if c.addr == "" {
		return nil, errors.New("未配置 Redis 地址")
	}
	conn, err := net.DialTimeout("tcp", c.addr, c.timeout)
	if err != nil {
		return nil, err
	}
	if err := conn.SetDeadline(time.Now().Add(c.timeout)); err != nil {
		conn.Close()
		return nil, err
	}
	if c.password != "" {
		if _, err := c.exec(conn, "AUTH", c.password); err != nil {
			conn.Close()
			return nil, fmt.Errorf("AUTH 失败: %w", err)
		}
	}
	return conn, nil
}

// Get 读取字符串键。found=false 表示键不存在。
func (c *Client) Get(key string) (val string, found bool, err error) {
	conn, err := c.dial()
	if err != nil {
		return "", false, err
	}
	defer conn.Close()
	reply, err := c.exec(conn, "GET", key)
	if err != nil {
		return "", false, err
	}
	if reply == nil {
		return "", false, nil
	}
	s, ok := reply.(string)
	if !ok {
		return "", false, fmt.Errorf("GET 返回类型异常: %T", reply)
	}
	return s, true, nil
}

// Set 覆盖写字符串键。
func (c *Client) Set(key, val string) error {
	conn, err := c.dial()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = c.exec(conn, "SET", key, val)
	return err
}

// SetNXEX 仅当键不存在时写入。ttl>0 时附带过期（分布式轮换锁用）；ttl<=0 为持久键。
// 返回是否写入成功（键已存在则为 false）。
func (c *Client) SetNXEX(key, val string, ttl time.Duration) (bool, error) {
	conn, err := c.dial()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	args := []string{"SET", key, val, "NX"}
	if ms := int64(ttl / time.Millisecond); ms > 0 {
		args = append(args, "PX", strconv.FormatInt(ms, 10))
	}
	reply, err := c.exec(conn, args...)
	if err != nil {
		return false, err
	}
	return reply != nil, nil // NX 失败时返回 nil bulk
}

// exec 发送一条命令并解析回复。返回：简单串/整型→对应 Go 值；bulk 空→nil；错误回复→error。
func (c *Client) exec(conn net.Conn, args ...string) (interface{}, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return nil, err
	}
	r := bufio.NewReader(conn)
	return readReply(r)
}

func readReply(r *bufio.Reader) (interface{}, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return nil, errors.New("空回复")
	}
	switch line[0] {
	case '+': // 简单字符串
		return line[1:], nil
	case '-': // 错误
		return nil, errors.New(line[1:])
	case ':': // 整型
		return strconv.ParseInt(line[1:], 10, 64)
	case '$': // bulk string
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil // nil bulk
		}
		buf := make([]byte, n+2) // 含结尾 \r\n
		if _, err := readFull(r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	default:
		return nil, fmt.Errorf("未知回复类型: %q", line)
	}
}

func readFull(r *bufio.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
