// Package accesstoken 接入密钥应用服务（切片 G）：增删改查 + 自动生成/重置密钥。
// 列表只回显掩码；完整密钥仅新建/重置时返回一次。
package accesstoken

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf8"

	domainaccesstoken "zweb-server/internal/domain/accesstoken"
)

var (
	ErrNameRequired = errors.New("名称不能为空")
	ErrNameTooLong  = errors.New("名称不能超过 128 个字符")
	ErrTokenTooLong = errors.New("Token 长度不能超过 128")
	ErrTokenComma   = errors.New("Token 不能包含英文逗号")
	ErrTokenExists  = errors.New("Token 已存在，请换一个")
	ErrNotFound     = errors.New("接入密钥不存在")
)

// Service 接入密钥应用服务。
type Service struct {
	repo domainaccesstoken.Repository
}

func NewService(repo domainaccesstoken.Repository) *Service { return &Service{repo: repo} }

// List 分页列表（Token 已掩码）。
func (s *Service) List(page, count int) ([]*domainaccesstoken.AccessToken, int64, error) {
	if page <= 0 {
		page = 1
	}
	if count <= 0 || count > 200 {
		count = 15
	}
	list, total, err := s.repo.List(page, count)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*domainaccesstoken.AccessToken, 0, len(list))
	for _, t := range list {
		cp := *t
		cp.Token = maskToken(cp.Token)
		out = append(out, &cp)
	}
	return out, total, nil
}

// CreateInput 新建入参。
type CreateInput struct {
	Name    string
	Token   string
	Remark  string
	Enabled bool
}

// Create 新建接入密钥；Token 留空自动生成。返回完整 Token。
func (s *Service) Create(in CreateInput) (*domainaccesstoken.AccessToken, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(name) > 128 {
		return nil, ErrNameTooLong
	}
	token := strings.TrimSpace(in.Token)
	if token == "" {
		gen, err := generateToken()
		if err != nil {
			return nil, err
		}
		token = gen
	}
	if len(token) > 128 {
		return nil, ErrTokenTooLong
	}
	if strings.Contains(token, ",") {
		return nil, ErrTokenComma
	}
	existing, err := s.repo.GetByToken(token)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrTokenExists
	}
	row := &domainaccesstoken.AccessToken{
		Name: name, Token: token, Enabled: in.Enabled, Remark: strings.TrimSpace(in.Remark),
	}
	if err := s.repo.Create(row); err != nil {
		return nil, err
	}
	return row, nil
}

// Update 修改名称 / 备注 / 启用（Token 本身不可改，换发走 Reset）。
func (s *Service) Update(id int64, name, remark string, enabled bool) (*domainaccesstoken.AccessToken, error) {
	row, err := s.repo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrNotFound
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(name) > 128 {
		return nil, ErrNameTooLong
	}
	row.Name = name
	row.Remark = strings.TrimSpace(remark)
	row.Enabled = enabled
	if err := s.repo.Update(row); err != nil {
		return nil, err
	}
	row.Token = maskToken(row.Token)
	return row, nil
}

// SetEnabled 启用 / 停用。
func (s *Service) SetEnabled(id int64, enabled bool) error {
	row, err := s.repo.GetByID(id)
	if err != nil {
		return err
	}
	if row == nil {
		return ErrNotFound
	}
	row.Enabled = enabled
	return s.repo.Update(row)
}

// Reset 换发新 Token，返回完整串（仅此一次）。
func (s *Service) Reset(id int64) (string, error) {
	row, err := s.repo.GetByID(id)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", ErrNotFound
	}
	token, err := generateToken()
	if err != nil {
		return "", err
	}
	row.Token = token
	if err := s.repo.Update(row); err != nil {
		return "", err
	}
	return token, nil
}

// Delete 删除。
func (s *Service) Delete(id int64) error {
	row, err := s.repo.GetByID(id)
	if err != nil {
		return err
	}
	if row == nil {
		return ErrNotFound
	}
	return s.repo.Delete(id)
}

// maskToken 掩码：保留首尾 4 位，其余用 **** 代替；过短则整体隐藏。
func maskToken(token string) string {
	if len(token) <= 8 {
		return "****"
	}
	return token[:4] + "****" + token[len(token)-4:]
}

func generateToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
