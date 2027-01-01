package rules

import (
	"context"

	"go.laravel.com/validation"
)

type UniqueServiceIDs struct{}

func (UniqueServiceIDs) Validate(_ context.Context, field validation.Field) error {
	ids, ok := field.Value.([]int64)
	if !ok {
		return field.Fail("Please choose active Services offered by this Sex Worker.")
	}

	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return field.Fail("Please choose active Services offered by this Sex Worker.")
		}
		if _, dup := seen[id]; dup {
			return field.Fail("Each Service can only be selected once.")
		}
		seen[id] = struct{}{}
	}

	return nil
}
