package persistence

import (
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/gbcode"
	"zweb-server/internal/infrastructure/persistence/model"
)

// GBCodeSeqRepository zws_gb_code_seq 的 GORM 实现：按前缀原子取号。
type GBCodeSeqRepository struct {
	db *gorm.DB
}

func NewGBCodeSeqRepository(db *gorm.DB) *GBCodeSeqRepository { return &GBCodeSeqRepository{db: db} }

var _ gbcode.SeqRepository = (*GBCodeSeqRepository)(nil)

// NextSeq 原子地取下一个序号（从 1 开始）。
// 使用 INSERT … ON DUPLICATE KEY UPDATE 单语句完成取号，事务内再读回本事务领取的值。
func (r *GBCodeSeqRepository) NextSeq(prefix string) (int64, error) {
	now := time.Now().Format("2006-01-02 15:04:05")
	var seq int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			"INSERT INTO zws_gb_code_seq(`prefix`,`next_seq`,`update_time`) VALUES(?,1,?) "+
				"ON DUPLICATE KEY UPDATE `next_seq` = `next_seq` + 1, `update_time` = VALUES(`update_time`)",
			prefix, now,
		).Error; err != nil {
			return err
		}
		var m model.GBCodeSeq
		if err := tx.Where("prefix = ?", prefix).First(&m).Error; err != nil {
			return err
		}
		seq = m.NextSeq
		return nil
	})
	if err != nil {
		return 0, err
	}
	return seq, nil
}
