package persistence

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"zweb-server/internal/domain/dict"
	"zweb-server/internal/infrastructure/persistence/model"
)

// errBuiltin 内置类型/项不可删除。
var errBuiltin = errors.New("内置字典不可删除")

// DictRepository zws_dict_type / zws_dict_item 的 GORM 实现。
type DictRepository struct {
	db *gorm.DB
}

func NewDictRepository(db *gorm.DB) *DictRepository { return &DictRepository{db: db} }

const dictTimeLayout = "2006-01-02 15:04:05"

func (r *DictRepository) ListItems(typeCode string, enabledOnly bool) ([]*dict.Item, error) {
	q := r.db.Model(&model.DictItem{}).Where("type_code = ?", typeCode)
	if enabledOnly {
		q = q.Where("enabled = ?", true)
	}
	var ms []model.DictItem
	if err := q.Order("sort ASC, id ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*dict.Item, 0, len(ms))
	for i := range ms {
		out = append(out, toDictItem(&ms[i]))
	}
	return out, nil
}

func (r *DictRepository) ListTypes() ([]*dict.Type, error) {
	var ms []model.DictType
	if err := r.db.Order("sort ASC, id ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]*dict.Type, 0, len(ms))
	for i := range ms {
		t := &dict.Type{ID: ms[i].ID, Code: ms[i].Code, Name: ms[i].Name, Builtin: ms[i].Builtin, Sort: ms[i].Sort}
		if ms[i].Remark != nil {
			t.Remark = *ms[i].Remark
		}
		out = append(out, t)
	}
	return out, nil
}

func (r *DictRepository) CreateType(t *dict.Type) error {
	now := time.Now().Format(dictTimeLayout)
	m := &model.DictType{Code: t.Code, Name: t.Name, Remark: strPtr(t.Remark), Builtin: t.Builtin, Sort: t.Sort, CreateTime: now, UpdateTime: now}
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	t.ID = m.ID
	return nil
}

func (r *DictRepository) UpdateType(t *dict.Type) error {
	return r.db.Model(&model.DictType{}).Where("id = ?", t.ID).Updates(map[string]any{
		"name":        t.Name,
		"remark":      strPtr(t.Remark),
		"sort":        t.Sort,
		"update_time": time.Now().Format(dictTimeLayout),
	}).Error
}

func (r *DictRepository) DeleteType(id int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var t model.DictType
		if err := tx.First(&t, id).Error; err != nil {
			return err
		}
		if t.Builtin {
			return errBuiltin
		}
		if err := tx.Where("type_code = ?", t.Code).Delete(&model.DictItem{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.DictType{}, id).Error
	})
}

func (r *DictRepository) CreateItem(it *dict.Item) error {
	now := time.Now().Format(dictTimeLayout)
	m := &model.DictItem{TypeCode: it.TypeCode, Value: it.Value, Label: it.Label, Sort: it.Sort,
		Enabled: it.Enabled, Builtin: it.Builtin, Remark: strPtr(it.Remark), CreateTime: now, UpdateTime: now}
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	it.ID = m.ID
	return nil
}

func (r *DictRepository) UpdateItem(it *dict.Item) error {
	return r.db.Model(&model.DictItem{}).Where("id = ?", it.ID).Updates(map[string]any{
		"label":       it.Label,
		"sort":        it.Sort,
		"enabled":     it.Enabled,
		"remark":      strPtr(it.Remark),
		"update_time": time.Now().Format(dictTimeLayout),
	}).Error
}

func (r *DictRepository) DeleteItem(id int64) error {
	var m model.DictItem
	if err := r.db.First(&m, id).Error; err != nil {
		return err
	}
	if m.Builtin {
		return errBuiltin
	}
	return r.db.Delete(&model.DictItem{}, id).Error
}

func toDictItem(m *model.DictItem) *dict.Item {
	it := &dict.Item{ID: m.ID, TypeCode: m.TypeCode, Value: m.Value, Label: m.Label,
		Sort: m.Sort, Enabled: m.Enabled, Builtin: m.Builtin}
	if m.Remark != nil {
		it.Remark = *m.Remark
	}
	return it
}
