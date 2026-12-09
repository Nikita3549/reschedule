package notifier

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-telegram/bot"

	"reschedule/internal/lesson"
)

const maxMessageLen = 4096
const limitNotice = "\n\n⚠️ Превышен лимит сообщения"

var weekdays = [...]string{"Воскресенье", "Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота"}

var shortWeekdays = [...]string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"}

var months = [...]string{
	"", "января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

var kindNames = map[lesson.Kind]string{
	lesson.KindCredit:       "Зачет",
	lesson.KindExam:         "Экзамен",
	lesson.KindGradedCredit: "Зачет дифференцированный",
	lesson.KindLecture:      "Лекция",
	lesson.KindSeminar:      "Семинар",
	lesson.KindPractice:     "Практика",
	lesson.KindLab:          "Лабораторная",
	lesson.KindSelfStudy:    "УСР",
}

var kindIcons = map[lesson.Kind]string{
	lesson.KindCredit:       "✅",
	lesson.KindExam:         "🎓",
	lesson.KindGradedCredit: "✅",
	lesson.KindLecture:      "📖",
	lesson.KindSeminar:      "📝",
	lesson.KindPractice:     "📝",
	lesson.KindLab:          "💻",
	lesson.KindSelfStudy:    "💻",
}

const daySeparator = "\n\n\\-\\-\\-\n\n"

type day struct {
	date    time.Time
	lessons []lesson.Lesson
}

func formatAdded(ls []lesson.Lesson) string {
	if len(ls) == 0 {
		return ""
	}

	days := groupByDay(ls)

	var header string
	switch {
	case len(ls) == 1:
		header = "🆕 *Добавлена пара*"
	case len(days) == 1:
		header = "🆕 *Добавлены пары*"
	default:
		from, to := days[0].date, days[len(days)-1].date
		header = fmt.Sprintf("🗓 *Расписание на %s – %s*", bot.EscapeMarkdown(from.Format("02.01")), bot.EscapeMarkdown(to.Format("02.01")))
	}

	return formatMessage(header, daySeparator, dayBlocks(days, "*"))
}

func formatCanceled(ls []lesson.Lesson) string {
	if len(ls) == 0 {
		return ""
	}

	header := "❌ *Отменены пары*"
	if len(ls) == 1 {
		header = "❌ *Отменена пара*"
	}

	return formatMessage(header, daySeparator, dayBlocks(groupByDay(ls), "~"))
}

func formatDaily(ls []lesson.Lesson) string {
	if len(ls) == 0 {
		return ""
	}

	return formatMessage("🗓 *Расписание на завтра:*", daySeparator, dayBlocks(groupByDay(ls), "*"))
}

func formatWeek(ls []lesson.Lesson) string {
	if len(ls) == 0 {
		return ""
	}

	return formatMessage("🗓 *Расписание на неделю*", daySeparator, dayBlocks(groupByDay(ls), "*"))
}

func formatChanged(changes []lesson.Change) string {
	sorted := slices.SortedFunc(slices.Values(changes), func(a, b lesson.Change) int {
		return a.New.StartAt.Compare(b.New.StartAt)
	})

	blocks := make([]string, 0, len(sorted))
	for _, c := range sorted {
		if block := changeBlock(c); block != "" {
			blocks = append(blocks, block)
		}
	}
	if len(blocks) == 0 {
		return ""
	}

	return formatMessage("✏️ *Изменения в расписании*", "\n\n", blocks)
}

func changeBlock(c lesson.Change) string {
	fields := []struct {
		name     string
		old, new string
	}{
		{"Время", timeRange(c.Old), timeRange(c.New)},
		{"Тип", kindNames[c.Old.Kind], kindNames[c.New.Kind]},
		{"Корпус", string(c.Old.Location), string(c.New.Location)},
		{"Аудитория", c.Old.Room, c.New.Room},
		{"Преподаватель", c.Old.Teacher, c.New.Teacher},
	}

	var diff []string
	for _, f := range fields {
		if f.old == f.new {
			continue
		}
		diff = append(diff, fmt.Sprintf("%s: ~%s~ → *%s*", f.name, orDash(f.old), orDash(f.new)))
	}
	if len(diff) == 0 {
		return ""
	}

	title := fmt.Sprintf("*%s* `%s` *%s*", bot.EscapeMarkdown(shortDate(c.New.StartAt)), timeRange(c.New), bot.EscapeMarkdown(c.New.Subject))
	return title + "\n" + strings.Join(diff, "\n")
}

func dayBlocks(days []day, subjectStyle string) []string {
	blocks := make([]string, 0, len(days))
	for _, d := range days {
		ls := make([]string, 0, len(d.lessons))
		for _, l := range d.lessons {
			ls = append(ls, lessonBlock(l, subjectStyle))
		}
		blocks = append(blocks, fmt.Sprintf("📅 *%s*\n\n%s", bot.EscapeMarkdown(longDate(d.date)), strings.Join(ls, "\n\n")))
	}
	return blocks
}

func lessonBlock(l lesson.Lesson, subjectStyle string) string {
	marker, subject := "🔹", l.Subject
	if l.Kind == lesson.KindSelfStudy {
		marker, subject = "🟧", subject+" (УСР🏠)"
	}

	lines := []string{fmt.Sprintf("%s *%s* \\| %s%s%s", marker, timeRange(l), subjectStyle, bot.EscapeMarkdown(subject), subjectStyle)}
	if kind := kindNames[l.Kind]; kind != "" {
		lines = append(lines, "— "+kindIcons[l.Kind]+" "+kind)
	}
	if place := lessonPlace(l); place != "" {
		lines = append(lines, "— 📍 "+bot.EscapeMarkdown(place))
	}
	if l.Teacher != "" {
		lines = append(lines, "— "+teacherIcon(l.Teacher)+" "+bot.EscapeMarkdown(l.Teacher))
	}
	return strings.Join(lines, "\n")
}

func lessonPlace(l lesson.Lesson) string {
	var parts []string
	switch l.Location {
	case "":
	case lesson.LocationOnline:
		parts = append(parts, "Онлайн")
	default:
		parts = append(parts, "ул. "+string(l.Location))
	}
	if l.Room != "" {
		parts = append(parts, "ауд. "+l.Room)
	}
	return strings.Join(parts, ", ")
}

func teacherIcon(teacher string) string {
	switch {
	case strings.Contains(teacher, ","):
		return "👥"
	case strings.HasSuffix(teacher, "вна"), strings.HasSuffix(teacher, "чна"):
		return "👩🏼‍🏫"
	case strings.HasSuffix(teacher, "ич"):
		return "👨🏼‍🏫"
	default:
		return "👤"
	}
}

func groupByDay(ls []lesson.Lesson) []day {
	sorted := slices.SortedFunc(slices.Values(ls), func(a, b lesson.Lesson) int {
		return a.StartAt.Compare(b.StartAt)
	})

	var days []day
	for _, l := range sorted {
		start := l.StartAt.In(lesson.TZ)
		if n := len(days); n > 0 && sameDate(days[n-1].date, start) {
			days[n-1].lessons = append(days[n-1].lessons, l)
			continue
		}
		days = append(days, day{date: start, lessons: []lesson.Lesson{l}})
	}
	return days
}

func formatMessage(header, sep string, blocks []string) string {
	message := header + "\n\n" + strings.Join(blocks, sep)
	if utf8.RuneCountInString(message) <= maxMessageLen {
		return message
	}

	var b strings.Builder
	b.WriteString(header)
	remaining := maxMessageLen - utf8.RuneCountInString(header+limitNotice)
	next := "\n\n"
	for _, block := range blocks {
		size := utf8.RuneCountInString(next) + utf8.RuneCountInString(block)
		if size > remaining {
			break
		}
		b.WriteString(next)
		b.WriteString(block)
		remaining -= size
		next = sep
	}
	b.WriteString(limitNotice)
	return b.String()
}

func sameDate(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

func timeRange(l lesson.Lesson) string {
	return l.StartAt.In(lesson.TZ).Format("15:04") + " – " + l.EndAt.In(lesson.TZ).Format("15:04")
}

func longDate(t time.Time) string {
	t = t.In(lesson.TZ)
	return fmt.Sprintf("%s, %d %s", weekdays[t.Weekday()], t.Day(), months[t.Month()])
}

func shortDate(t time.Time) string {
	t = t.In(lesson.TZ)
	return fmt.Sprintf("%s, %d %s", shortWeekdays[t.Weekday()], t.Day(), months[t.Month()])
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return bot.EscapeMarkdown(s)
}
