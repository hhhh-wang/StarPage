package content

import "github.com/hhhh-wang/starpage/internal/identity"

func CommandPermission(operation string) string {
	if operation == "upsert_card_theme" || operation == "delete_card_theme" {
		return "ai.write"
	}
	return "works.write"
}

func ActorCanRunCommand(actor identity.Actor, operation string) bool {
	if actor.AdminID != "" {
		if actor.UserID != "" || actor.OrganizationID != "" || !identity.HasAdminPermission(actor.Role, CommandPermission(operation)) {
			return false
		}
		switch operation {
		case "patch_work", "restore_work", "purge_work", "curate_work", "curate_series", "upsert_card_theme", "delete_card_theme":
			return true
		}
		return false
	}
	if actor.UserID == "" {
		return false
	}
	switch operation {
	case "create_work", "patch_work", "delete_work", "restore_work", "purge_work", "duplicate_work",
		"create_series", "patch_series", "reorder_series", "patch_book", "add_character", "delete_character", "use_library_character",
		"create_library_character", "patch_library_character", "delete_library_character", "restore_library_character", "duplicate_library_character",
		"create_video", "patch_video", "create_card_set", "patch_card_set", "patch_card", "add_card", "delete_card":
		return true
	}
	return false
}

func ActorCanReadCommandResults(actor identity.Actor) bool {
	if actor.AdminID == "" {
		return actor.UserID != ""
	}
	return actor.UserID == "" && actor.OrganizationID == "" &&
		(identity.HasAdminPermission(actor.Role, "works.write") || identity.HasAdminPermission(actor.Role, "ai.write"))
}
