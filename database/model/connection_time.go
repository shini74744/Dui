package model

// A row holds the measured union for one inbound and one source IP.
// UserScope distinguishes the whole inbound from an authenticated unnamed user.
type ConnectionTime struct {
	InboundID      int    `gorm:"primaryKey;autoIncrement:false;index:idx_connection_recent,priority:1"`
	UserScope      bool   `gorm:"primaryKey;index:idx_connection_recent,priority:2"`
	Email          string `gorm:"primaryKey;index:idx_connection_recent,priority:3"`
	IP             string `gorm:"primaryKey"`
	FirstConnected int64
	LastConnected  int64 `gorm:"index:idx_connection_recent,priority:4,sort:desc"`
	Nanos          int64
}
