//go:build plugaccess

package agent

import (
	"errors"
	"testing"

	"zweb-server/internal/domain/plugin"
)

func TestAuthenticate(t *testing.T) {
	cases := []struct {
		name      string
		enroll    string
		existing  *plugin.Agent
		presented string
		wantIssue bool
		wantErr   error
	}{
		{"开发模式放行", "", nil, "", false, nil},
		{"全局口令首连签发", "enroll", nil, "enroll", true, nil},
		{"无agent错误口令", "enroll", nil, "bad", false, ErrUnauthorized},
		{"独占口令命中", "enroll", &plugin.Agent{Token: "own"}, "own", false, nil},
		{"全局口令回退", "enroll", &plugin.Agent{Token: "own"}, "enroll", false, nil},
		{"独占口令不匹配", "enroll", &plugin.Agent{Token: "own"}, "bad", false, ErrUnauthorized},
		{"已签发不再重发", "enroll", &plugin.Agent{Token: "own"}, "own", false, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &Service{token: c.enroll}
			issued, err := s.authenticate(c.existing, c.presented)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err=%v want=%v", err, c.wantErr)
			}
			if c.wantErr == nil {
				if c.wantIssue != (issued != "") {
					t.Fatalf("issued=%q wantIssue=%v", issued, c.wantIssue)
				}
			}
		})
	}
}

func TestTokenEq(t *testing.T) {
	if tokenEq("", "") {
		t.Fatal("空串不应相等")
	}
	if !tokenEq("abc", "abc") {
		t.Fatal("相同口令应相等")
	}
	if tokenEq("abc", "abd") {
		t.Fatal("不同口令不应相等")
	}
}

func TestNewToken(t *testing.T) {
	a, err := newToken()
	if err != nil || len(a) != 64 {
		t.Fatalf("token=%q err=%v", a, err)
	}
	b, _ := newToken()
	if a == b {
		t.Fatal("两次签发不应相同")
	}
}
