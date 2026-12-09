package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"gorm.io/gorm"

	"reschedule/internal/lesson"
	"reschedule/internal/notifier"
	"reschedule/internal/parser"
	"reschedule/internal/week"
	"reschedule/internal/weekmsg"
)

func migrateWeekMessages(ctx context.Context, db *gorm.DB, p *parser.Parser, n *notifier.Notifier) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec("INSERT INTO bot_migrations (name) VALUES (?) ON CONFLICT (name) DO NOTHING", "weekly_assessment_types")
		if result.Error != nil {
			return fmt.Errorf("claim weekly message migration: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return nil
		}
		return refreshWeekMessages(ctx, tx, p, n)
	})
}

func refreshWeekMessages(ctx context.Context, db *gorm.DB, p *parser.Parser, n *notifier.Notifier) error {
	var weeks []week.Week
	err := db.Where("id IN (?)", db.Model(&weekmsg.Message{}).Select("week_id")).Order("start_at").Find(&weeks).Error
	if err != nil {
		return fmt.Errorf("load weeks with messages: %w", err)
	}
	if len(weeks) == 0 {
		return nil
	}

	fetched, err := p.Fetch(ctx)
	if err != nil {
		return fmt.Errorf("fetch lesson types: %w", err)
	}
	if len(fetched) == 0 {
		return lesson.ErrEmptySchedule
	}
	for _, l := range fetched {
		switch l.Kind {
		case lesson.KindCredit, lesson.KindGradedCredit, lesson.KindExam:
			err := db.Model(&lesson.Lesson{}).Where("id = ? AND kind = ?", l.ID, "").Update("kind", l.Kind).Error
			if err != nil {
				return fmt.Errorf("restore type for lesson %s: %w", l.ID, err)
			}
		}
	}

	lessons := lesson.NewRepo(db)
	var errs []error
	for _, w := range weeks {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		ls, err := lessons.ListBetween(ctx, w.StartAt, w.End())
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, l := range ls {
			if l.Kind == "" {
				log.Printf("unknown lesson type: %s %s", l.StartAt.Format("2006-01-02 15:04"), l.Subject)
			}
		}
		if err := n.EditWeekMessages(ctx, w.ID, ls); err != nil {
			errs = append(errs, fmt.Errorf("edit messages for week %s: %w", w.ID, err))
		}
	}
	return errors.Join(errs...)
}
