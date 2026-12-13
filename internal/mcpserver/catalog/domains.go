package catalog

// specs is the CLI's overlay on the SDK catalog, in tool display order:
// the operations `fizzy mcp` serves, grouped into domains by the
// operation's SDK tag, each under its snake_case action name. Everything
// else about an action — method, path, params, body, traits — comes from
// the SDK catalog (see build.go).
//
// The list is an allowlist, not a tag filter: an operation a later SDK adds
// to a served tag stays unserved until someone adds it here, so a dependency
// bump never widens the tool surface on its own.
//
// Summary is set only where the operation's spec carries no description;
// where it does, the summary is the description's first sentence, and build
// refuses an overlay summary that would hide it.
var specs = []domainSpec{
	{
		Key: "identity", Tag: "Identity", Title: "Fizzy Identity",
		Blurb: "Who you are on Fizzy: the accounts your token can reach and your user in each. Call this first when the account slug is unknown.",
		Actions: []actionSpec{
			{ID: "GetMyIdentity", Action: "get_identity", Summary: "List the accounts the token can access, with your user record in each"},
		},
	},
	{
		Key: "boards", Tag: "Boards", Title: "Fizzy Boards",
		Blurb: "Fizzy boards: the kanban boards cards live on, who can access them, and public publication.",
		Actions: []actionSpec{
			{ID: "CreateBoard", Action: "create_board", Summary: "Create a board"},
			{ID: "DeleteBoard", Action: "delete_board", Summary: "Delete a board (board administrators only)"},
			{ID: "GetBoard", Action: "get_board", Summary: "Get one board"},
			{ID: "ListBoardAccesses", Action: "list_accesses", Summary: "List account users with their access and involvement for a board"},
			{ID: "ListBoards", Action: "list_boards", Summary: "List the boards you have access to"},
			{ID: "PublishBoard", Action: "publish_board", Summary: "Publish a board to a shareable public link (administrators only)"},
			{ID: "UnpublishBoard", Action: "unpublish_board", Summary: "Unpublish a board, removing public access (administrators only)"},
			{ID: "UpdateBoard", Action: "update_board"},
		},
	},
	{
		Key: "columns", Tag: "Columns", Title: "Fizzy Columns",
		Blurb: "Workflow columns on a Fizzy board. Cards in Maybe?, Not Now, or Done live outside columns; move cards between columns with the cards tool's triage_card.",
		Actions: []actionSpec{
			{ID: "CreateColumn", Action: "create_column", Summary: "Create a column on a board"},
			{ID: "DeleteColumn", Action: "delete_column", Summary: "Delete a column"},
			{ID: "GetColumn", Action: "get_column", Summary: "Get one column"},
			// Tagged Cards in the SDK; served here, beside the column it
			// lists, as it always has been.
			{ID: "ListColumnCards", Action: "list_cards", Tag: "Cards", Summary: "List the open cards in a column"},
			{ID: "ListColumns", Action: "list_columns", Summary: "List a board's columns"},
			{ID: "UpdateColumn", Action: "update_column"},
		},
	},
	{
		Key: "cards", Tag: "Cards", Title: "Fizzy Cards",
		Blurb: "Fizzy cards: create, find, and update cards; close and reopen; move between columns (triage), boards, and Not Now; tag, assign, watch, and mark golden.",
		Actions: []actionSpec{
			{ID: "CloseCard", Action: "close_card", Summary: "Close a card (move it to Done)"},
			{ID: "CreateCard", Action: "create_card", Summary: "Create a card on a board (new cards start in Maybe? triage)"},
			{ID: "DeleteCard", Action: "delete_card", Summary: "Delete a card (creator or board administrators only)"},
			{ID: "GetCard", Action: "get_card", Summary: "Get one card with its board, column, assignees, tags, and steps"},
			{ID: "ListCards", Action: "list_cards", Summary: "List cards you have access to, filtered by board, column, tag, assignee, state, or search terms"},
			{ID: "GoldCard", Action: "mark_golden", Summary: "Mark a card as golden"},
			{ID: "MoveCard", Action: "move_card", Summary: "Move a card to a different board"},
			{ID: "PostponeCard", Action: "postpone_card"},
			{ID: "ReopenCard", Action: "reopen_card", Summary: "Reopen a closed card"},
			{ID: "AssignCard", Action: "toggle_assignment"},
			{ID: "TagCard", Action: "toggle_tag"},
			{ID: "TriageCard", Action: "triage_card"},
			{ID: "UngoldCard", Action: "unmark_golden", Summary: "Remove golden status from a card"},
			{ID: "UnTriageCard", Action: "untriage_card"},
			{ID: "UnwatchCard", Action: "unwatch_card", Summary: "Unsubscribe from notifications for a card"},
			{ID: "UpdateCard", Action: "update_card"},
			{ID: "WatchCard", Action: "watch_card", Summary: "Subscribe to notifications for a card"},
		},
	},
	{
		Key: "comments", Tag: "Comments", Title: "Fizzy Comments",
		Blurb: "Comments on Fizzy cards, chronological. Bodies support rich text.",
		Actions: []actionSpec{
			{ID: "CreateComment", Action: "create_comment", Summary: "Comment on a card"},
			{ID: "DeleteComment", Action: "delete_comment", Summary: "Delete a comment (comment creator only)"},
			{ID: "GetComment", Action: "get_comment", Summary: "Get one comment"},
			{ID: "ListComments", Action: "list_comments", Summary: "List a card's comments, oldest first"},
			{ID: "UpdateComment", Action: "update_comment", Summary: "Update a comment (comment creator only)"},
		},
	},
	{
		Key: "steps", Tag: "Steps", Title: "Fizzy Steps",
		Blurb: "Steps: the checklist items on a Fizzy card.",
		Actions: []actionSpec{
			{ID: "CreateStep", Action: "create_step", Summary: "Add a step to a card"},
			{ID: "DeleteStep", Action: "delete_step", Summary: "Delete a step"},
			{ID: "GetStep", Action: "get_step", Summary: "Get one step"},
			{ID: "ListSteps", Action: "list_steps", Summary: "List a card's steps"},
			{ID: "UpdateStep", Action: "update_step"},
		},
	},
	{
		Key: "tags", Tag: "Tags", Title: "Fizzy Tags",
		Blurb: "Tags: the labels applied to cards, account-wide. Apply or remove them with the cards tool's toggle_tag.",
		Actions: []actionSpec{
			{ID: "ListTags", Action: "list_tags", Summary: "List the account's tags, alphabetically"},
		},
	},
	{
		Key: "users", Tag: "Users", Title: "Fizzy Users",
		Blurb: "Users: the people in the Fizzy account. Assign them to cards with the cards tool's toggle_assignment.",
		Actions: []actionSpec{
			{ID: "GetUser", Action: "get_user", Summary: "Get one user"},
			{ID: "ListUsers", Action: "list_users", Summary: "List the account's active users"},
		},
	},
}

// pagedBeyondSpec names operations Fizzy pages that the SDK spec declares
// no pagination for, each with the evidence. Serving them without page would
// strand every result past the first page. build refuses an entry once the
// SDK declares the pagination itself, so the overlay goes when the gap
// closes.
var pagedBeyondSpec = map[string]string{
	"ListBoardAccesses": "Boards::AccessesController#index pages with set_page_and_extract_portion_from",
}
