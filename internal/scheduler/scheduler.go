package scheduler

import (
	"bank-api/internal/repository"
	"context"
	"github.com/sirupsen/logrus"
	"time"
)

func Start(ctx context.Context, r *repository.Repo, d time.Duration, l *logrus.Logger) {
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if e := r.ProcessDue(ctx); e != nil {
					l.WithError(e).Error("credit scheduler failed")
				} else {
					l.Info("credit scheduler completed")
				}
			}
		}
	}()
}
