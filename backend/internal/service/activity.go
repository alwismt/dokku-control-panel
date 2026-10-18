package service

import (
	"context"
	"log"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

type ActivityInput struct {
	Action       string
	ResourceType string
	ResourceName string
	Actor        *model.Actor
	Result       string
	Message      string
	Metadata     any
}

func LogActivity(ctx context.Context, activity *repo.Activity, in ActivityInput) {
	meta := security.SerializeMetadata(in.Metadata)
	var userID, userEmail, resName, msg *string
	if in.Actor != nil {
		if in.Actor.ID != "" {
			userID = &in.Actor.ID
		}
		if in.Actor.Email != "" {
			userEmail = &in.Actor.Email
		}
	}
	if in.ResourceName != "" {
		resName = &in.ResourceName
	}
	if in.Message != "" {
		m := security.SafeErrorMessage(nil, in.Message)
		if m != "" {
			msg = &m
		}
	}
	err := activity.Insert(ctx, security.NewID(), in.Action, in.ResourceType, resName, userID, userEmail, in.Result, msg, meta, time.Now().UnixMilli())
	if err != nil {
		log.Printf("[activity] failed to persist: %s", security.SafeErrorMessage(err, "error"))
	}
}

func WithActivity[T any](ctx context.Context, activity *repo.Activity, in ActivityInput, fn func() (T, error)) (T, error) {
	v, err := fn()
	if err != nil {
		in.Result = "error"
		in.Message = security.SafeErrorMessage(err, "error")
		LogActivity(ctx, activity, in)
		var zero T
		return zero, err
	}
	in.Result = "success"
	LogActivity(ctx, activity, in)
	return v, nil
}
