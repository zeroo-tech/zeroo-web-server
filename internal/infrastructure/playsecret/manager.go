// Package playsecret 管理播放验签的共享密钥：持久化到 Redis、周期轮换、提供签名与下发。
//
// 密钥以单值 JSON 存于 Redis：
//
//	{"cur":"<hex>","prev":"<hex>","prevUntil":<unix>,"rotateAt":<unix>}
//
// - cur：当前签名密钥；
// - prev/prevUntil：上一把密钥及其失效时间，轮换宽限期内新旧都接受；
// - rotateAt：下次轮换时间。
//
// 签名算法与 zmedia-fusion 验签端一致：token = hex(HMAC-SHA256(secret, "app/stream?exp"))。
package playsecret

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"zweb-server/internal/infrastructure/redisstore"
)

// Options 密钥管理参数。
type Options struct {
	Key       string        // Redis 键
	TTL       time.Duration // 令牌有效期
	Rotate    time.Duration // 轮换周期（0=不轮换）
	Grace     time.Duration // 轮换宽限
	Reconcile time.Duration // 与 Redis 对齐的周期（默认 30s）
	Logger    func(format string, args ...any)
}

type state struct {
	Cur       string `json:"cur"`
	Prev      string `json:"prev"`
	PrevUntil int64  `json:"prevUntil"`
	RotateAt  int64  `json:"rotateAt"`
}

// Manager 实现 playurl.Signer，并额外提供 Secrets() 供向流媒体下发。
type Manager struct {
	store *redisstore.Client
	opt   Options

	mu    sync.RWMutex
	cur   string
	prev  string
	prevU int64
	ready bool
}

// New 构造；store 为 Redis 客户端。
func New(store *redisstore.Client, opt Options) *Manager {
	if opt.Reconcile <= 0 {
		opt.Reconcile = 30 * time.Second
	}
	if opt.Logger == nil {
		opt.Logger = log.Printf
	}
	return &Manager{store: store, opt: opt}
}

// Enabled 恒为 true（Manager 仅在功能开启时创建）。
func (m *Manager) Enabled() bool { return true }

// Start 载入或初始化密钥，并启动周期对齐/轮换协程。
func (m *Manager) Start(ctx context.Context) error {
	if err := m.loadOrCreate(); err != nil {
		return err
	}
	go m.loop(ctx)
	return nil
}

// SignToken 计算某路流的签名与过期时间。
func (m *Manager) SignToken(app, stream string) (string, int64, bool) {
	m.mu.RLock()
	cur := m.cur
	ready := m.ready
	m.mu.RUnlock()
	if !ready || cur == "" {
		return "", 0, false
	}
	exp := time.Now().Add(m.opt.TTL).Unix()
	canonical := app + "/" + stream + "?" + strconv.FormatInt(exp, 10)
	return hmacHex(cur, canonical), exp, true
}

// Secrets 返回当前密钥与宽限内有效的上一把（供下发流媒体）。
func (m *Manager) Secrets() (cur, prev string, ok bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.ready || m.cur == "" {
		return "", "", false
	}
	p := m.prev
	if time.Now().Unix() > m.prevU {
		p = ""
	}
	return m.cur, p, true
}

func (m *Manager) loadOrCreate() error {
	st, found, err := m.read()
	if err != nil {
		return err
	}
	if !found {
		now := time.Now().Unix()
		cur, err := newSecret()
		if err != nil {
			return err
		}
		st = &state{Cur: cur, RotateAt: m.nextRotate(now)}
		// 用 NX 防止多实例并发初始化互相覆盖。
		won, err := m.store.SetNXEX(m.opt.Key, encode(st), time.Duration(0))
		if err != nil {
			return err
		}
		if !won {
			// 别的实例先写了，读它。
			if st, found, err = m.read(); err != nil || !found {
				return fmt.Errorf("并发初始化后读取失败: %v", err)
			}
		}
	}
	m.apply(st)
	m.opt.Logger("[playsecret] loaded (cur len=%d prev=%v)", len(st.Cur), st.Prev != "")
	return nil
}

func (m *Manager) loop(ctx context.Context) {
	ticker := time.NewTicker(m.opt.Reconcile)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.reconcile()
		}
	}
}

func (m *Manager) reconcile() {
	st, found, err := m.read()
	if err != nil {
		m.opt.Logger("[playsecret] reconcile 读 Redis 失败: %v", err)
		return
	}
	if found {
		m.apply(st)
	}
	if m.opt.Rotate <= 0 {
		return
	}
	if time.Now().Unix() < st.RotateAt {
		return
	}
	// 到轮换点：拿锁，避免多实例重复轮换。
	lockKey := m.opt.Key + ":rotate_lock"
	won, err := m.store.SetNXEX(lockKey, "1", 30*time.Second)
	if err != nil || !won {
		return
	}
	// 拿锁后重读，确认仍然到期（防止别的实例刚轮换过）。
	st, found, err = m.read()
	if err != nil || !found {
		return
	}
	now := time.Now().Unix()
	if now < st.RotateAt {
		return
	}
	newCur, err := newSecret()
	if err != nil {
		m.opt.Logger("[playsecret] 生成新密钥失败: %v", err)
		return
	}
	rotated := &state{
		Cur:       newCur,
		Prev:      st.Cur,
		PrevUntil: now + int64(m.opt.Grace/time.Second),
		RotateAt:  m.nextRotate(now),
	}
	if err := m.store.Set(m.opt.Key, encode(rotated)); err != nil {
		m.opt.Logger("[playsecret] 写回轮换密钥失败: %v", err)
		return
	}
	m.apply(rotated)
	m.opt.Logger("[playsecret] 已轮换密钥（旧密钥宽限至 %d）", rotated.PrevUntil)
}

func (m *Manager) read() (*state, bool, error) {
	val, found, err := m.store.Get(m.opt.Key)
	if err != nil || !found {
		return nil, found, err
	}
	var st state
	if err := json.Unmarshal([]byte(val), &st); err != nil {
		return nil, false, fmt.Errorf("密钥 JSON 解析失败: %w", err)
	}
	if st.Cur == "" {
		return nil, false, fmt.Errorf("密钥为空")
	}
	return &st, true, nil
}

func (m *Manager) apply(st *state) {
	m.mu.Lock()
	m.cur = st.Cur
	m.prev = st.Prev
	m.prevU = st.PrevUntil
	m.ready = true
	m.mu.Unlock()
}

func (m *Manager) nextRotate(now int64) int64 {
	if m.opt.Rotate <= 0 {
		return 0
	}
	return now + int64(m.opt.Rotate/time.Second)
}

func encode(st *state) string {
	b, _ := json.Marshal(st)
	return string(b)
}

func newSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hmacHex(secret, msg string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg))
	return hex.EncodeToString(mac.Sum(nil))
}
