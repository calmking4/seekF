package models

import (
	"time"
)

// Knowledge 知识库文档元数据
type Knowledge struct {
	Id           int64      `gorm:"column:id;primaryKey;comment:自增id"`
	Uuid         string     `gorm:"column:uuid;uniqueIndex;type:varchar(32);not null;comment:唯一标识"`
	UserId       string     `gorm:"column:user_id;index;type:varchar(32);not null;comment:用户id"`
	FileName     string     `gorm:"column:file_name;type:varchar(255);not null;comment:文件名"`
	FileUrl      string     `gorm:"column:file_url;type:varchar(500);not null;comment:文件URL"`
	FileType     string     `gorm:"column:file_type;type:varchar(10);not null;comment:文件类型"`
	ChunkCount   int        `gorm:"column:chunk_count;default:0;comment:向量块数量"`
	CreatedAt    time.Time  `gorm:"column:created_at;type:datetime;not null;comment:创建时间"`
	ImportStatus string     `gorm:"column:import_status;type:varchar(16);not null;default:ready;comment:导入状态 pending待处理 parsing解析中 indexing索引中 ready可检索 failed失败 deleting删除中"`
	ImportError  string     `gorm:"column:import_error;type:varchar(255);not null;default:'';comment:导入失败提示"`
	SourceKey    string     `gorm:"column:source_key;type:varchar(500);not null;default:'';comment:导入原文件的OSS对象键，历史文档为空"`
	ParserTaskID string     `gorm:"column:parser_task_id;type:varchar(128);not null;default:'';comment:智谱Lite异步解析任务标识"`
	ParsedText   *string    `gorm:"column:parsed_text;type:longtext;comment:用于分块与预览的规范化解析文本"`
	LeaseUntil   *time.Time `gorm:"column:lease_until;type:datetime(3);comment:后台处理租约截止时间"`
}

// TableName 返回知识库文档表名。
func (Knowledge) TableName() string {
	return "knowledge"
}
