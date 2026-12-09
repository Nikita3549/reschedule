package lesson

import "time"

var TZ = time.FixedZone("Europe/Minsk", 3*60*60)

type Kind string

const (
	KindLecture      Kind = "lecture"
	KindSeminar      Kind = "seminar"
	KindPractice     Kind = "practice"
	KindLab          Kind = "lab"
	KindSelfStudy    Kind = "self_study"
	KindCredit       Kind = "credit"
	KindExam         Kind = "exam"
	KindGradedCredit Kind = "graded_credit"
)

type Location string

const (
	LocationM15      Location = "м15"
	LocationM5       Location = "м5"
	LocationOboynaya Location = "Обойная 7"
	LocationOnline   Location = "УСР"
	LocationShorsa   Location = "Щорса 5а"
)

type Lesson struct {
	ID       string    `gorm:"column:id;primaryKey"`
	StartAt  time.Time `gorm:"column:start_at;not null"`
	EndAt    time.Time `gorm:"column:end_at;not null"`
	Subject  string    `gorm:"column:subject;not null"`
	Kind     Kind      `gorm:"column:kind;not null"`
	Room     string    `gorm:"column:room;not null"`
	Location Location  `gorm:"column:location;not null"`
	Teacher  string    `gorm:"column:teacher;not null"`
	Hide     bool      `gorm:"column:hide;not null;"`
}

func (Lesson) TableName() string {
	return "lessons"
}

type Change struct {
	Old Lesson
	New Lesson
}

type Changes struct {
	NewWeekLessons []Lesson
	Added          []Lesson
	Canceled       []Lesson
	Changed        []Change
}

func (c Changes) HasNoChangeAlerts() bool {
	return len(c.Added) == 0 && len(c.Canceled) == 0 && len(c.Changed) == 0
}

func (c Changes) Visible() Changes {
	var v Changes
	for _, l := range c.Added {
		if !l.Hide {
			v.Added = append(v.Added, l)
		}
	}
	for _, l := range c.Canceled {
		if !l.Hide {
			v.Canceled = append(v.Canceled, l)
		}
	}
	for _, ch := range c.Changed {
		if !ch.New.Hide {
			v.Changed = append(v.Changed, ch)
		}
	}
	for _, l := range c.NewWeekLessons {
		if !l.Hide {
			v.NewWeekLessons = append(v.NewWeekLessons, l)
		}
	}
	return v
}
