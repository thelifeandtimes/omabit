//go:build !linux || !amd64

package runtimequalify

import (
	"context"
	"errors"
)

func ReviewMaintenance(context.Context, ManagedState) (MaintenanceReview, error) {
	return MaintenanceReview{}, errors.New("maintenance recovery requires Linux/amd64")
}
func ResolveMaintenance(context.Context, ManagedState, MaintenanceReview, string, func() error) error {
	return errors.New("maintenance recovery requires Linux/amd64")
}
