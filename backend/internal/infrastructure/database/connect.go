package database

import (
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"halo-canvas/migrations"
)

// Store 封装数据库连接池，仅允许 bootstrap 注入到各业务域的 model 层（禁止 controller 与 service 持有）。
type Store struct {
	DB *gorm.DB
}

func NewMemory() *Store {
	return &Store{DB: nil}
}

func (s *Store) Enabled() bool {
	return s != nil && s.DB != nil
}

// ConnectAndMigrate 连接 PostgreSQL 并执行内嵌 Goose 迁移（严禁使用 GORM AutoMigrate）。
func ConnectAndMigrate(dsn string) (*Store, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("extract sql.DB: %w", err)
	}
	if err := RunMigrations(sqlDB); err != nil {
		return nil, err
	}
	return &Store{DB: db}, nil
}

func RunMigrations(sqlDB *sql.DB) error {
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("goose set dialect: %w", err)
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	return nil
}
