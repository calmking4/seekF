package userreq

// ChatMessageRequest 聊天消息请求
type ChatMessageRequest struct {
	ClientMessageId string   `json:"client_msg_id"` // 网页生成的请求编号，重试时保持不变。
	SessionId       string   `json:"session_id"`
	Type            int8     `json:"type"`
	Content         string   `json:"content"`
	Url             string   `json:"url"`
	ImageURLs       []string `json:"image_urls,omitempty"`
	SendId          string   `json:"send_id"`
	SendName        string   `json:"send_name"`
	SendAvatar      string   `json:"send_avatar"`
	ReceiveId       string   `json:"receive_id"`
	FileSize        string   `json:"file_size"`
	FileType        string   `json:"file_type"`
	FileName        string   `json:"file_name"`
}
