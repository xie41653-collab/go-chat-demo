package constant

// 响应业务码与 HTTP 状态独立。
const (
	Success         = "00000"
	InvalidArgument = "A0400"
	Unauthenticated = "A0301"
	Forbidden       = "A0303"
	NotFound        = "A0404"
	Conflict        = "A0409"
	Internal        = "B0001"
	Unavailable     = "B0503"
)
