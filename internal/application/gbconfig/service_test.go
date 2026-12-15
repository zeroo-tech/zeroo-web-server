package gbconfig

import (
	"errors"
	"testing"

	domcatalog "zweb-server/internal/domain/catalog"
	domaingb "zweb-server/internal/domain/gbconfig"
)

type fakeRepo struct{ cfg *domaingb.Config }

func (r *fakeRepo) Get() (*domaingb.Config, error) { return r.cfg, nil }

func (r *fakeRepo) Update(c *domaingb.Config) error {
	cp := *c
	r.cfg = &cp
	return nil
}

type fakeRegions struct{ list []*domcatalog.Region }

func (f fakeRegions) ListAllRegions() ([]*domcatalog.Region, error) { return f.list, nil }

func TestSaveValidatesPlatformID(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	svc.SetRegionProvider(fakeRegions{list: []*domcatalog.Region{{Code: "34", Name: "安徽省"}}})

	// 合法：中心 34020000 落在根区划 34 内；国标域为空时默认取前 10 位。
	got, err := svc.Save(&domaingb.Config{DeviceID: "34020000002000000001", Port: 5060})
	if err != nil {
		t.Fatalf("save valid: %v", err)
	}
	if got.Domain != "3402000000" {
		t.Fatalf("domain default = %q", got.Domain)
	}

	cases := []struct {
		name string
		id   string
	}{
		{"长度不足", "340200000020"},
		{"类型非平台设备", "34020000002150000001"},
		{"行业不在字典", "34020000152000000001"},
		{"网络不在字典", "3402000000200000000A"},
		{"中心与根区划不一致", "11010000002000000001"},
	}
	for _, c := range cases {
		if _, err := svc.Save(&domaingb.Config{DeviceID: c.id, Port: 5060}); err == nil {
			t.Fatalf("%s: expected error for %s", c.name, c.id)
		}
	}
}

func TestSaveSkipsRootRegionWhenNoRegions(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	svc.SetRegionProvider(fakeRegions{})
	if _, err := svc.Save(&domaingb.Config{DeviceID: "11010000002000000001", Port: 5060}); err != nil {
		t.Fatalf("no regions should skip root check: %v", err)
	}
}

func TestSavePortInvalid(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	_, err := svc.Save(&domaingb.Config{DeviceID: "34020000002000000001", Port: 0})
	if !errors.Is(err, ErrPortInvalid) {
		t.Fatalf("expected ErrPortInvalid, got %v", err)
	}
}
