package garmin

import (
	"context"
	"encoding/json"
	"strconv"
	"time"
)

type activity struct {
	identity
	extendedActivity
	ID         int64                    `json:"activityId"`
	Owner      int64                    `json:"ownerId"`
	Name       string                   `json:"ownerDisplayName"`
	Parent     int64                    `json:"parentId"`
	Begin      int64                    `json:"beginTimestamp"`
	Start      string                   `json:"startTimeGMT"`
	End        string                   `json:"endTimeGMT"`
	StartLocal json.RawMessage          `json:"startTimeLocal"`
	EndLocal   json.RawMessage          `json:"endTimeLocal"`
	Type       watchField[activityType] `json:"activityType"`
	Seconds    float64                  `json:"duration"`
}

func (c *client) activities(ctx context.Context, b *batch) error {
	const pageSize = 50
	var rows []activity
	for page := range 100 {
		var items []activity
		path := "/activitylist-service/activities/search/activities?" + b.dates() + "&start=" + strconv.Itoa(page*pageSize) + "&limit=" + strconv.Itoa(pageSize)
		if err := c.get(ctx, path, &items); err != nil {
			return err
		}
		rows = append(rows, items...)
		if len(items) < pageSize {
			break
		}
		if page == 99 {
			return errResponse
		}
	}
	unique := uniqueIDs(rows, func(a activity) int64 { return a.ID })
	for _, a := range rows {
		if !unique[a.ID] || !a.matches(c.cfg.profile, false) || a.Owner != c.cfg.profile ||
			(a.Name != "" && a.Name != c.cfg.name) || a.Parent != 0 || a.Seconds <= 0 || a.Seconds > 31*86400 {
			b.skipped++
			continue
		}
		start, _ := time.Parse(time.DateTime, a.Start)
		if a.Begin > 0 {
			start = time.UnixMilli(a.Begin).UTC()
		}
		end := start.Add(time.Duration(a.Seconds * float64(time.Second)))
		if a.End != "" {
			end, _ = time.Parse(time.DateTime, a.End)
		}
		if !b.contains(start) || end.UnixMicro() <= start.UnixMicro() || end.Sub(start) > 31*24*time.Hour {
			b.skipped++
			continue
		}
		group := recordID("activity", a.ID)
		b.add(group, "session", "training_duration", "min", a.Seconds/60, start, &end)
		if b.cfg.extendedEnabled {
			a.queue(b, group, start, end, a.Seconds)
		}
		if b.cfg.contextEnabled {
			a.addContext(b, group, start, end)
		}
	}
	return nil
}
