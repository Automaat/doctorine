package journal

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type question struct {
	key, label string
}

var interviews = map[string][]question{
	"morning": {
		{"morning_rest", "Jak bardzo czujesz się wyspany?"},
		{"energy", "Ile masz teraz energii?"},
		{"mood", "W jakim nastroju się obudziłeś? (1 zły, 5 dobry)"},
		{"getting_up", "Jak trudno było Ci wstać?"},
		{"sleepiness", "Jak bardzo chce Ci się jeszcze spać?"},
		{"morning_drive", "Jak bardzo chce Ci się zacząć dzień?"},
	},
	"daytime": {{"sleepiness", "Senność"}, {"interest", "Zainteresowanie"}, {"focus", "Skupienie"}},
	"evening": {{"initiation_difficulty", "Trudność z rozpoczęciem działania"}, {"pleasure", "Przyjemność"}, {"overload", "Przeciążenie"}, {"day_rating", "Ocena dnia"}},
}

var quickEvents = []question{{"nap", "Drzemka"}, {"meal", "Posiłek"}, {"hobby", "Hobby"}, {"focus", "Skupienie"}}

const detailsHint = "\nSzczegóły tylko po zalogowaniu w Doctorine → Journal → Add entry. Nie odpisuj tekstem."

func scoreRow(prefix, label string) []button {
	row := make([]button, 0, 5)
	for score := 1; score <= 5; score++ {
		digit := strconv.Itoa(score)
		row = append(row, button{label + digit, prefix + digit})
	}
	return row
}

func keyboard(plan deliveryPlan, nonce string) (string, [][]button) {
	kind := plan.kind
	prefix := nonce + ":"
	switch kind {
	case "pair":
		return "Połączyć z Doctorine?", [][]button{{{"Połącz", prefix + "pair"}}}
	case "menu":
		return "Energia · 1 (mało) – 5 (dużo)", [][]button{scoreRow(prefix, "")}
	case "quick", "events":
		rows := [][]button{}
		for i, event := range quickEvents {
			if i%2 == 0 {
				rows = append(rows, []button{})
			}
			rows[i/2] = append(rows[i/2], button{event.label, prefix + event.key})
		}
		text := "Zapisz jedno zdarzenie (teraz, 5 min na wybór)."
		if kind == "quick" {
			text += " Po zapisie lub wygaśnięciu użyj ostatniego przycisku, aby ponownie otworzyć menu."
			rows = append(rows, []button{{"Otwórz menu", prefix + "open"}})
		}
		return text + detailsHint, rows
	}
	text, rows := interviewKeyboard(kind, prefix, 0, !plan.snoozed, "")
	if plan.slot == "dayReminder" {
		text = "Przypomnienie. " + text
	}
	return text, rows
}

func interviewKeyboard(kind, prefix string, answered int, later bool, result string) (string, [][]button) {
	questions := interviews[kind]
	if len(questions) == 0 {
		return "", nil
	}
	text := "Oceń wybrane pozycje w ciągu " + strconv.Itoa(int(interviewLifetime/time.Minute)) + " minut od wysłania ankiety. 1 – bardzo nisko, 5 – bardzo wysoko."
	if kind == "morning" {
		text = "Dzień dobry! Zanim sprawdzisz pomiary, oceń swój poranek. 1 – wcale, 5 – bardzo. Wystarczy jedna odpowiedź. Masz " + strconv.Itoa(int(interviewLifetime/time.Minute)) + " minut od wysłania."
	}
	var legend strings.Builder
	rows := [][]button{}
	for i, q := range questions {
		letter := string(rune('A' + i))
		legend.WriteString("\n" + letter + " · " + q.label)
		if answered&(1<<i) != 0 {
			legend.WriteString(" ✅")
		} else if result == "" {
			rows = append(rows, scoreRow(prefix+letter, letter+" "))
		}
	}
	if result != "" {
		return result + legend.String(), rows
	}
	controls := []button{{"Pomiń", prefix + "skip"}}
	if later && answered == 0 {
		controls = append(controls, button{"Za 15 min", prefix + "later"})
	}
	rows = append(rows, controls)
	if kind == "morning" {
		return text + legend.String() + "\nWięcej w Doctorine → Dziennik → Dodaj wpis → Poranek.", rows
	}
	return text + legend.String() + detailsHint, rows
}

func (p schedule) canSnooze(now time.Time) bool {
	at := now.Add(15 * time.Minute)
	return at.Day() == now.Day() && !p.quiet(at)
}

func (s *telegramState) openRequest(data string) bool {
	shortcut := s.progress.Shortcut
	return s.Status == "paired" && shortcut.Nonce != "" && data == shortcut.Nonce+":open"
}

func (b *Telegram) applyButtons(ctx context.Context, tx pgx.Tx, s *telegramState, action string) (bool, error) {
	now := s.lastUpdate.In(b.zone)
	entry := Entry{Source: "telegram", ClientID: s.prompt, Revision: 1}
	observed := now
	if at := s.progress.EveningAt.In(b.zone); s.progress.Kind == "evening" && !at.IsZero() && at.Format(time.DateOnly) != now.Format(time.DateOnly) {
		observed = at
	}
	entry.ObservedAt = observed.Format("2006-01-02T15:04:05.000000Z07:00")
	entry.Timezone = b.zone.String()
	if s.progress.Kind == "quick" || s.progress.Kind == "events" {
		for _, event := range quickEvents {
			if action == event.key {
				entry.Kind = event.key
				break
			}
		}
		if entry.Kind == "" {
			return false, nil
		}
		s.prompt = ""
	} else {
		questions := interviews[s.progress.Kind]
		if len(questions) == 0 {
			return false, nil
		}
		switch action {
		case "skip":
			s.prompt = ""
			return true, nil
		case "later":
			if s.progress.Snoozed || s.progress.Answered != 0 || !s.schedule.canSnooze(now) || observed.Day() != now.Day() {
				return false, nil
			}
			s.progress.ResumeAt = now.Add(15 * time.Minute)
			s.prompt = ""
			return true, nil
		}
		if len(action) != 2 || action[0] < 'A' || action[1] < '1' || action[1] > '5' {
			return false, nil
		}
		i := int(action[0] - 'A')
		if i >= len(questions) || s.progress.Answered&(1<<i) != 0 {
			return false, nil
		}
		s.progress.Answered |= 1 << i
		if s.progress.Answered == (1<<len(questions))-1 {
			s.prompt = ""
		}
		key := questions[i].key
		entry.ClientID += "." + key
		entry.Kind = "check_in"
		entry.Scores = map[string]int{key: int(action[1] - '0')}
	}
	if !entry.validate() {
		return false, ErrConflict
	}
	var origin telegramOrigin
	if entry.Kind == "check_in" {
		origin = telegramOrigin{s.progress.Kind, now.Format("2006-01-02T15:04:05.000000Z07:00")}
	}
	return true, saveLocked(ctx, tx, b.owner, entry, origin)
}
