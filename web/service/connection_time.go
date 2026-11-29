package service

import (
	"fmt"
	"strings"
	"x-ui/core/xray/connectiontime"
	"x-ui/database"
	"x-ui/database/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ConnectionTimingActive() bool {
	proc := p.Load()
	return proc != nil && proc.ConnectionTimingActive()
}

func saveConnectionTimes(rows []connectiontime.Delta) error {
	db := database.GetDB()
	if db == nil {
		return fmt.Errorf("database unavailable")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var inbounds []model.Inbound
		if err := tx.Select("id,tag,port").Find(&inbounds).Error; err != nil {
			return err
		}
		type endpoint struct {
			tag  string
			port int
		}
		ids := make(map[endpoint]int, len(inbounds))
		for _, in := range inbounds {
			tag := in.Tag
			if tag == "" {
				tag = fmt.Sprintf("inbound-%d", in.Port)
			}
			ids[endpoint{tag, in.Port}] = in.Id
		}
		records := make([]model.ConnectionTime, 0, len(rows))
		for _, r := range rows {
			id := ids[endpoint{r.Tag, r.Port}]
			if id == 0 {
				continue
			}
			records = append(records, model.ConnectionTime{InboundID: id, UserScope: r.User, Email: r.Email, IP: r.IP, FirstConnected: r.First, LastConnected: r.Last, Nanos: r.Nanos})
		}
		if len(records) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "inbound_id"}, {Name: "user_scope"}, {Name: "email"}, {Name: "ip"}},
			DoUpdates: clause.Assignments(map[string]any{
				"first_connected": gorm.Expr("MIN(first_connected,excluded.first_connected)"),
				"last_connected":  gorm.Expr("MAX(last_connected,excluded.last_connected)"),
				"nanos":           gorm.Expr("nanos + excluded.nanos"),
			}),
		}).CreateInBatches(&records, 100).Error
	})
}

// Include recent measured connections even after access.log rotates. Older
// rows already present in the log or current socket list retain their totals.
func SourceConnectionTimes(db *gorm.DB, id int, email *string, ips []string) (map[string]model.ConnectionTime, error) {
	user := ""
	if email != nil {
		user = strings.ToLower(strings.TrimSpace(*email))
	}
	scope := func() *gorm.DB { return db.Where("inbound_id=? AND user_scope=? AND email=?", id, email != nil, user) }
	result := map[string]model.ConnectionTime{}
	var rows []model.ConnectionTime
	if err := scope().Order("last_connected DESC").Limit(200).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		result[r.IP] = r
	}
	for len(ips) > 0 {
		n := min(400, len(ips))
		rows = nil
		if err := scope().Where("ip IN ?", ips[:n]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			result[r.IP] = r
		}
		ips = ips[n:]
	}
	return result, nil
}
