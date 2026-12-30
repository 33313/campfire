package mcp

type hints struct {
	ReadOnly    bool `json:"readOnlyHint"`
	Destructive bool `json:"destructiveHint"`
	Idempotent  bool `json:"idempotentHint"`
	OpenWorld   bool `json:"openWorldHint"`
}

var (
	reads    = hints{ReadOnly: true, Idempotent: true}
	adds     = hints{}
	sets     = hints{Idempotent: true}
	replaces = hints{Destructive: true, Idempotent: true}
)

var toolHints = map[string]hints{
	"list_teams":          reads,
	"get_team":            reads,
	"list_team_members":   reads,
	"list_work_states":    reads,
	"list_users":          reads,
	"list_labels":         reads,
	"get_board":           reads,
	"get_backlog":         reads,
	"list_items":          reads,
	"get_item":            reads,
	"lookup_item":         reads,
	"list_buckets":        reads,
	"get_bucket_contents": reads,
	"get_item_impact":     reads,
	"list_comments":       reads,
	"get_log":             reads,
	"list_saved_views":    reads,

	"create_item":       adds,
	"clone_item":        adds,
	"split_item":        adds,
	"add_comment":       adds,
	"create_saved_view": adds,

	"move_item":    sets,
	"rank_item":    sets,
	"add_label":    sets,
	"add_relation": sets,

	"update_item":       replaces,
	"bulk_edit_items":   replaces,
	"update_comment":    replaces,
	"update_saved_view": replaces,
	"remove_label":      replaces,
	"remove_relation":   replaces,
	"delete_saved_view": replaces,
}
