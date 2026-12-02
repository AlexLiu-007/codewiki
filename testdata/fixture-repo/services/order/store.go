package store

import (
	"database/sql"
	"errors"

	"example.com/order"
)

// sqlStore 是 Store 接口的 SQL 实现。
type sqlStore struct {
	db *sql.DB
}

// Open 建立连接池并校验可用性。
func Open(dsn string) (*sqlStore, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(20)
	return &sqlStore{db: db}, nil
}

// Create 写入一笔订单。状态默认置为 pending，由后续流程推进。
func (s *sqlStore) Create(o main.Order) error {
	if o.ID == "" {
		return errors.New("order id is required")
	}
	_, err := s.db.Exec(
		"INSERT INTO orders (id, customer, amount_cents, status) VALUES ($1,$2,$3,$4)",
		o.ID, o.Customer, o.Amount, "pending",
	)
	return err
}

// Get 按 ID 读取单笔订单，不存在时返回 sql.ErrNoRows。
func (s *sqlStore) Get(id string) (main.Order, error) {
	var o main.Order
	err := s.db.QueryRow(
		"SELECT id, customer, amount_cents, status FROM orders WHERE id=$1", id,
	).Scan(&o.ID, &o.Customer, &o.Amount, &o.Status)
	return o, err
}

// List 返回全部订单。生产环境应分页，此处为示例简化。
func (s *sqlStore) List() ([]main.Order, error) {
	rows, err := s.db.Query("SELECT id, customer, amount_cents, status FROM orders")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []main.Order
	for rows.Next() {
		var o main.Order
		if err := rows.Scan(&o.ID, &o.Customer, &o.Amount, &o.Status); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
