package journal

type Morning struct {
	Wake         string `json:"wake,omitempty"`
	Snoozes      *int   `json:"snoozes,omitempty"`
	AwakeMinutes *int   `json:"awake_minutes,omitempty"`
	Awakenings   *bool  `json:"awakenings,omitempty"`
	Anxiety      *bool  `json:"anxiety,omitempty"`
	Fog          *bool  `json:"fog,omitempty"`
}

func (m Morning) valid() bool {
	return m != (Morning{}) && (m.Wake == "" || m.Wake == "alarm" || m.Wake == "natural" || m.Wake == "other") &&
		(m.Snoozes == nil || *m.Snoozes >= 0 && *m.Snoozes <= 99) &&
		(m.AwakeMinutes == nil || *m.AwakeMinutes >= 0 && *m.AwakeMinutes < 1440)
}
