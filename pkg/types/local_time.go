package types

import "time"

// LocalTime 使用带时区的 RFC3339，兼容数据库时间字段。
type LocalTime = time.Time
