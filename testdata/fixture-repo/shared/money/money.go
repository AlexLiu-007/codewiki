// Package money 提供金额的基础运算。
// 全系统约定：金额一律以「分」为单位的 int64 表示，绝不用浮点。
package money

import "errors"

// ErrNegative 表示金额为负，业务上不允许。
var ErrNegative = errors.New("amount must not be negative")

// Cents 是一个以分为单位的金额。
type Cents int64

// Add 返回两笔金额之和。
func (c Cents) Add(other Cents) (Cents, error) {
	if c < 0 || other < 0 {
		return 0, ErrNegative
	}
	return c + other, nil
}

// Valid 判断金额是否可用于下单。
func (c Cents) Valid() bool {
	return c > 0
}

// String 以「元」的形式格式化，仅用于展示。
func (c Cents) String() string {
	sign := ""
	v := c
	if v < 0 {
		sign = "-"
		v = -v
	}
	return sign + itoa(int64(v)/100) + "." + pad2(int64(v)%100)
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	return string(b)
}

func pad2(v int64) string {
	if v < 10 {
		return "0" + itoa(v)
	}
	return itoa(v)
}
