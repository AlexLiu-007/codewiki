package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"example.com/shared/money"
	"example.com/order/store"
)

// Order 表示一笔客户订单。金额以分为单位存储，避免浮点误差。
type Order struct {
	ID       string `json:"id" db:"id"`
	Customer string `json:"customer" db:"customer"`
	Amount   int64  `json:"amount_cents" db:"amount_cents"`
	Status   string `json:"status" db:"status"`
}

// Store 是订单持久化的抽象，便于测试时替换为内存实现。
type Store interface {
	Create(o Order) error
	Get(id string) (Order, error)
	List() ([]Order, error)
}

func main() {
	dsn := os.Getenv("ORDER_DB_DSN")
	if dsn == "" {
		log.Fatal("ORDER_DB_DSN 未设置，拒绝以未配置状态启动")
	}
	port := os.Getenv("ORDER_PORT")
	if port == "" {
		port = "8080"
	}

	st, err := store.Open(dsn)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}

	http.HandleFunc("/api/orders", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		orders, err := st.List()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(orders)
	})
	http.HandleFunc("/api/orders/create", handleCreate(st))

	log.Printf("订单服务监听 :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatal(err)
	}
}

// handleCreate 接收下单请求。金额必须为正，否则视为非法请求。
func handleCreate(st Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var o Order
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if o.Amount <= 0 {
			http.Error(w, "amount must be positive", http.StatusUnprocessableEntity)
			return
		}
		// 金额合法性统一走 shared/money 的不变式，避免各服务各写一套
		if !money.Cents(o.Amount).Valid() {
			http.Error(w, "invalid amount", http.StatusUnprocessableEntity)
			return
		}
		if err := st.Create(o); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}
}

// 健康检查端点，供负载均衡探活。
func healthz(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

