//go:build plugaccess

package objectstore

import (
	"testing"

	"zweb-server/internal/domain/infra"
)

func TestParseEndpoint(t *testing.T) {
	cases := []struct {
		in      string
		useSSL  bool
		wantHP  string
		wantSec bool
		wantOK  bool
	}{
		{"192.168.1.10:9000", false, "192.168.1.10:9000", false, true},
		{"http://127.0.0.1:9000", false, "127.0.0.1:9000", false, true},
		{"http://127.0.0.1:9000/", false, "127.0.0.1:9000", false, true},
		{"https://s3.example.com", false, "s3.example.com", true, true},
		{"http://s3.example.com", true, "s3.example.com", false, true},
		{"   ", false, "", false, false},
		{"http://", false, "", false, false},
	}
	for _, c := range cases {
		hp, sec, ok := parseEndpoint(c.in, c.useSSL)
		if hp != c.wantHP || sec != c.wantSec || ok != c.wantOK {
			t.Errorf("parseEndpoint(%q,%v) = (%q,%v,%v), want (%q,%v,%v)",
				c.in, c.useSSL, hp, sec, ok, c.wantHP, c.wantSec, c.wantOK)
		}
	}
}

func TestNewAcceptsSchemeEndpoint(t *testing.T) {
	// 带 http:// 的端点曾因重复 scheme 导致 minio.New 失败、图片无法解析。
	store, err := New(&infra.ObjectStoreConfig{
		Enabled: true, Endpoint: "http://127.0.0.1:9000", Bucket: "zws",
		AccessKey: "ak", SecretKey: "sk",
	})
	if err != nil {
		t.Fatalf("New 失败: %v", err)
	}
	if !store.Enabled() {
		t.Fatalf("store 未启用")
	}
	if got := store.PublicURL("a/b.jpg"); got != "http://127.0.0.1:9000/zws/a/b.jpg" {
		t.Errorf("PublicURL = %q", got)
	}
}
