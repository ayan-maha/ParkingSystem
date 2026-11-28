package grpcsvc

import (
	"context"
	"log"
	"time"
)

// RunExpiration periodically submits expiration commands.
// It does not access or modify the application state directly.
func (s *ParkingServer) RunExpiration(
	ctx context.Context,
	interval time.Duration,
) {

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			requestCtx, cancel := context.WithTimeout(
				ctx,
				5*time.Second,
			)

			result, err := s.exec.Submit(
				requestCtx,
				expireReservationsCommand(time.Now().UTC()),
			)

			cancel()

			if err != nil {
				if ctx.Err() != nil {
					return
				}

				log.Printf(
					"[%s] expiration command: %v",
					s.NodeID, err,
				)

				continue
			}

			if err := resultError(result); err != nil {
				log.Printf(
					"[%s] expiration result: %v",
					s.NodeID, err,
				)
			}
		}
	}
}
