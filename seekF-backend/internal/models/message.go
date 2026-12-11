package models

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"path"
	"strings"
	"time"
)

// Message 保存用户私聊及 AI 对话的文字和文件消息。
type Message struct {
	Id               int64           `gorm:"column:id;primaryKey;comment:自增id"`
	Uuid             string          `gorm:"column:uuid;uniqueIndex;type:char(20);not null;comment:消息uuid"`
	SessionId        string          `gorm:"column:session_id;index;type:char(20);not null;comment:会话uuid"`
	Type             int8            `gorm:"column:type;not null;comment:消息类型：0文本，2文件，9已撤回私聊占位；用户私聊和AI对话共用"`
	Content          string          `gorm:"column:content;type:TEXT;comment:消息内容"`
	Url              string          `gorm:"column:url;type:char(255);comment:消息url"`
	ImageURLs        json.RawMessage `gorm:"column:image_urls;type:json;comment:聊天图片URL数组，按上传顺序保存"`
	Sources          string          `gorm:"column:sources;type:TEXT;comment:搜索来源JSON"`
	Posts            string          `gorm:"column:posts;type:TEXT;comment:帖子数据JSON"`
	SendId           string          `gorm:"column:send_id;index;type:char(20);not null;comment:发送者uuid"`
	SendName         string          `gorm:"column:send_name;type:varchar(20);not null;comment:发送者昵称"`
	SendAvatar       string          `gorm:"column:send_avatar;type:varchar(255);not null;comment:发送者头像"`
	ReceiveId        string          `gorm:"column:receive_id;index;type:char(20);not null;comment:接受者uuid"`
	FileType         string          `gorm:"column:file_type;type:char(10);comment:文件类型"`
	FileName         string          `gorm:"column:file_name;type:varchar(50);comment:文件名"`
	FileSize         string          `gorm:"column:file_size;type:char(20);comment:文件大小"`
	Status           int8            `gorm:"column:status;not null;comment:状态，0.未发送，1.已发送"`
	CreatedAt        time.Time       `gorm:"column:created_at;not null;comment:创建时间"`
	SendAt           sql.NullTime    `gorm:"column:send_at;comment:发送时间"`
	SendDeletedAt    *time.Time      `gorm:"column:send_deleted_at;type:datetime(3);comment:发送方个人删除时间，NULL表示对发送方可见，仅用于用户私聊"`
	ReceiveDeletedAt *time.Time      `gorm:"column:receive_deleted_at;type:datetime(3);comment:接收方个人删除时间，NULL表示对接收方可见，仅用于用户私聊"`
}

// TableName 返回聊天消息表名。
func (Message) TableName() string {
	return "message"
}

// ImageAddresses 返回图片列表，并读取尚未迁移的旧单图消息。
func (m Message) ImageAddresses() []string {
	if m.Type != 2 {
		return nil
	}
	var urls []string
	if len(m.ImageURLs) > 0 && json.Unmarshal(m.ImageURLs, &urls) == nil && len(urls) > 0 {
		return urls
	}
	if m.Url == "" {
		return nil
	}
	fileType := strings.ToLower(m.FileType)
	if fileType == "image" || fileType == "ai_image" || strings.HasPrefix(fileType, "image/") || strings.HasPrefix(m.ReceiveId, "A") {
		return []string{m.Url}
	}
	parsed, err := url.Parse(m.Url)
	if err != nil {
		return nil
	}
	if strings.Contains(parsed.Path, "/messages/images/") || strings.Contains(parsed.Path, "/message_image/") {
		return []string{m.Url}
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp":
		if fileType == "" || fileType == "file" {
			return []string{m.Url}
		}
	}
	return nil
}
