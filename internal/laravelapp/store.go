package laravelapp

// AppStore is the narrow persistence surface shared by all migrated Laravel
// slices. It still aliases the legacy store; no Laravel ORM/schema ownership
// is implied.
type AppStore interface {
	authStore
	labelStore
	issueStore
	discussionStore
	pullStore
}
