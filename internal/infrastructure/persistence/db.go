package persistence

import (
	"fmt"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"zweb-server/internal/config"
)

// Open 打开数据库连接。表结构由 sql/init_zws_mysql.sql 管理（SSOT），
// 业务代码不做 CREATE/ALTER TABLE，故此处不 AutoMigrate。
// 字符集固定 utf8mb4、连接池用 database/sql 缺省值，不开放给页面配置。
func Open(cfg config.MySQLConfig) (*gorm.DB, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	return db, nil
}

// Pinger 数据库连通性探测（基础设施页状态用）。
type Pinger struct {
	db *gorm.DB
}

func NewPinger(db *gorm.DB) *Pinger { return &Pinger{db: db} }

// Ping 复用连接池做一次 Ping。
func (p *Pinger) Ping() error {
	sqlDB, err := p.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Ping()
}
