package workspaces

import (
	"strconv"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/services"
)

// Events streams workspace-list invalidation hints with Laravel's SSE
// response primitive. Payloads stay volatile hints; the browser re-fetches
// the server-rendered list fragment instead of trusting streamed HTML or
// client-side markdown/data reconstruction.
func Events(r *lweb.Request) *lweb.Response {
	hub := services.From(r).Hub
	if hub == nil {
		return lweb.Abort(404)
	}

	ch, unsub := hub.Subscribe(liveupdates.WorkspacesTopic)
	return lweb.StreamEvents(func(send func(lweb.Event) error) error {
		defer unsub()
		for {
			select {
			case <-r.Done():
				return nil
			case change := <-ch:
				if err := send(lweb.Event{
					Name: change.Kind,
					Data: change,
					ID:   strconv.FormatInt(change.Seq, 10),
				}); err != nil {
					return err
				}
			}
		}
	})
}
