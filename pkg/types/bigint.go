package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// BigInt 在 JSON 中使用字符串，避免 JavaScript 精度丢失。
type BigInt int64

// MarshalJSON 输出十进制字符串。
func (v BigInt) MarshalJSON() ([]byte, error) { return json.Marshal(strconv.FormatInt(int64(v), 10)) }

// UnmarshalJSON 接受整数或十进制字符串。
func (v *BigInt) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return fmt.Errorf("ID 不允许 null")
	}
	raw := string(data)
	if len(raw) > 0 && raw[0] == '"' {
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("解析 ID: %w", err)
	}
	*v = BigInt(n)
	return nil
}
