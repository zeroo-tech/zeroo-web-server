package persistence

import "gorm.io/gorm"

// gbCodeInUse 20 位国标编码统一查重（平台 / 分组 / 设备 / 通道 / 区划编码映射）。
// excludeGroupID > 0 时排除该分组自身（分组修改场景）。
func gbCodeInUse(db *gorm.DB, code string, excludeGroupID int64) (bool, error) {
	if code == "" {
		return false, nil
	}
	checks := []struct {
		sql  string
		args []any
	}{
		{"SELECT COUNT(*) FROM zws_group WHERE code = ? AND id <> ?", []any{code, excludeGroupID}},
		{"SELECT COUNT(*) FROM zws_device WHERE gb_code = ?", []any{code}},
		{"SELECT COUNT(*) FROM zws_channel WHERE gb_code = ?", []any{code}},
		{"SELECT COUNT(*) FROM zws_region_code_mapping WHERE gb_code = ?", []any{code}},
		{"SELECT COUNT(*) FROM zws_gb_sip_config WHERE id = 1 AND device_id = ?", []any{code}},
	}
	for _, c := range checks {
		var n int64
		if err := db.Raw(c.sql, c.args...).Scan(&n).Error; err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}
