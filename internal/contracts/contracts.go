package contracts

type ServiceError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

type ServiceResponse struct {
	OK     bool          `json:"ok"`
	Result string        `json:"result,omitempty"`
	Error  *ServiceError `json:"error,omitempty"`
}

type WebSearchRequest struct {
	Query      string `json:"query"`
	MaxResults int    `json:"max_results"`
}

type MemorySaveRequest struct {
	UserID   int64  `json:"user_id"`
	Key      string `json:"key"`
	Value    string `json:"value"`
	Category string `json:"category"`
}

type MemoryRecallRequest struct {
	UserID int64  `json:"user_id"`
	Query  string `json:"query"`
}

type MemoryDeleteRequest struct {
	UserID int64  `json:"user_id"`
	Key    string `json:"key"`
}

type MemoryListRequest struct {
	UserID   int64   `json:"user_id"`
	Category *string `json:"category"`
}
